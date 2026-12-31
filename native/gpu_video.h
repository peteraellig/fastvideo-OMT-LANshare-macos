// GPU-only video processing on the Mac: packed UYVY -> Metal compute (deinterlace, scale, colour matrix) -> NV12 -> VideoToolbox.
// The counterpart of gpu_video.h/direct_nv12.h (D3D11, NVENC/Quick Sync) of the Windows version, with the same filter:
// each output pixel integrates its source footprint; bob uses only the lines of the selected field.
#pragma once
#import <CoreVideo/CoreVideo.h>
#import <Metal/Metal.h>
#import <VideoToolbox/VideoToolbox.h>
#include <atomic>
#include <condition_variable>
#include <deque>
#include <functional>
#include <mutex>
#include <stdexcept>
#include <string>
#include <thread>
#include <vector>

inline void oscheck(OSStatus status,const char* what){if(status!=noErr)throw std::runtime_error(std::string(what)+" failed ("+std::to_string(int(status))+")");}

static const char* nv12Shader=R"METAL(
#include <metal_stdlib>
using namespace metal;
struct Params { int sw, sh, stride, field, plane, matrix; float2 scale; };
// Y, Cb, Cr of one source pixel in 8 bit values.
static float3 line(device const uchar4* src, constant Params& p, int x, int y) {
    uchar4 v = src[y * (p.stride / 4) + x / 2];
    return float3((x & 1) ? v.w : v.y, v.x, v.z);
}
static float3 pixel(device const uchar4* src, constant Params& p, int x, int y) {
    x = clamp(x, 0, p.sw - 1); y = clamp(y, 0, p.sh - 1);
    if (p.field < 0 || (y & 1) == p.field) return line(src, p, x, y);
    int above = max(y - 1, p.field), below = min(y + 1, p.sh - 2 + p.field);
    return (line(src, p, x, above) + line(src, p, x, below)) * 0.5;
}
kernel void nv12(device const uchar4* src [[buffer(0)]], constant Params& p [[buffer(1)]],
                 texture2d<float, access::write> target [[texture(0)]], uint2 at [[thread_position_in_grid]]) {
    if (at.x >= target.get_width() || at.y >= target.get_height()) return;
    float2 lo = float2(at) * p.scale, hi = lo + p.scale;
    float3 sum = 0; float weight = 0;
    for (int y = int(floor(lo.y)); y < int(ceil(hi.y)); ++y) {
        float wy = max(0.0, min(hi.y, y + 1.0) - max(lo.y, float(y)));
        for (int x = int(floor(lo.x)); x < int(ceil(hi.x)); ++x) {
            float w = wy * max(0.0, min(hi.x, x + 1.0) - max(lo.x, float(x)));
            sum += pixel(src, p, x, y) * w; weight += w;
        }
    }
    float3 v = sum / max(weight, 0.00001);
    if (p.matrix) { // BT.601 -> BT.709, limited range
        float cb = v.y - 128, cr = v.z - 128;
        v = float3(v.x - 0.115550 * cb - 0.207938 * cr, 128 + 1.018640 * cb + 0.114618 * cr, 128 + 0.075049 * cb + 1.025327 * cr);
    }
    v /= 255;
    target.write(p.plane ? float4(v.y, v.z, 0, 1) : float4(v.x, 0, 0, 1), at);
}
)METAL";

class GpuVideo {
public:
    using Output=std::function<void(const uint8_t*,size_t,int64_t,bool)>;
    std::string adapterName;
private:
    struct Params{int32_t sw,sh,stride,field,plane,matrix;float scaleX,scaleY;};
    static constexpr int SLOTS=3; // pictures on the way through the GPU and the encoder
    id<MTLDevice> device;id<MTLCommandQueue> queue;id<MTLComputePipelineState> pipeline;
    id<MTLBuffer> uploads[SLOTS];int slot=0;id<MTLBuffer> current;int currentStride=0;
    CVMetalTextureCacheRef cache=nullptr;CVPixelBufferPoolRef pool=nullptr;VTCompressionSessionRef session=nullptr;
    int sw,sh,ow,oh;bool hevc,matrix;Output output;
    std::mutex errorMutex;std::string error;
    std::vector<uint8_t> unit;

    int64_t copyUs=0,gpuUs=0,waitUs=0;
    std::atomic<int64_t> delaySum{0},delayMax{0},pictures{0}; // microseconds from the hand-over to the encoder
    static int64_t now(){return int64_t(clock_gettime_nsec_np(CLOCK_UPTIME_RAW)/1000);}

    // VTCompressionSessionEncodeFrame waits for the encoder (17 ms for a UHD picture on an M4). It runs on a thread of its
    // own, so that the next picture is received and converted meanwhile. At most one picture waits; a source faster than
    // the encoder then loses pictures in the receiver, before they are encoded.
    struct Job{CVPixelBufferRef picture;int64_t pts;bool key;};
    std::mutex jobMutex;std::condition_variable jobChange;std::deque<Job> jobs;bool stopping=false;std::thread worker;
    void work(){
        for(;;){
            Job job;
            {std::unique_lock lock(jobMutex);jobChange.wait(lock,[&]{return stopping||!jobs.empty();});
                if(jobs.empty())return;job=jobs.front();jobs.pop_front();}
            jobChange.notify_all();
            @autoreleasepool{
                NSDictionary* options=job.key?@{(__bridge NSString*)kVTEncodeFrameOptionKey_ForceKeyFrame:@YES}:nil;
                const OSStatus status=VTCompressionSessionEncodeFrame(session,job.picture,CMTimeMake(job.pts,90000),kCMTimeInvalid,(__bridge CFDictionaryRef)options,(void*)now(),nullptr);
                CVPixelBufferRelease(job.picture);
                if(status!=noErr){std::lock_guard lock(errorMutex);if(error.empty())error="Hardware encoder failed ("+std::to_string(int(status))+")";}
            }
        }
    }
    void hand(CVPixelBufferRef picture,int64_t pts,bool key){
        {std::unique_lock lock(jobMutex);jobChange.wait(lock,[&]{return jobs.empty();});jobs.push_back({picture,pts,key});}
        jobChange.notify_all();
    }

    static void encoded(void* self,void* since,OSStatus status,VTEncodeInfoFlags,CMSampleBufferRef sample){
        auto& me=*static_cast<GpuVideo*>(self);
        const int64_t delay=now()-int64_t(since);me.delaySum+=delay;me.delayMax=std::max<int64_t>(me.delayMax,delay);++me.pictures;
        try{oscheck(status,"Hardware encoder");if(sample)me.emit(sample);} // no sample: the encoder left this picture out
        catch(const std::exception& e){std::lock_guard lock(me.errorMutex);if(me.error.empty())me.error=e.what();}
    }
    void emit(CMSampleBufferRef sample){
        static const uint8_t start[4]={0,0,0,1};
        bool key=true;
        if(CFArrayRef list=CMSampleBufferGetSampleAttachmentsArray(sample,false);list&&CFArrayGetCount(list)>0){
            auto value=(CFBooleanRef)CFDictionaryGetValue((CFDictionaryRef)CFArrayGetValueAtIndex(list,0),kCMSampleAttachmentKey_NotSync);
            key=!value||!CFBooleanGetValue(value);
        }
        unit.clear();
        CMFormatDescriptionRef format=CMSampleBufferGetFormatDescription(sample);int prefix=4;size_t sets=0;
        auto set=[&](size_t i,const uint8_t** p,size_t* n){return hevc?CMVideoFormatDescriptionGetHEVCParameterSetAtIndex(format,i,p,n,&sets,&prefix)
            :CMVideoFormatDescriptionGetH264ParameterSetAtIndex(format,i,p,n,&sets,&prefix);};
        const uint8_t* bytes=nullptr;size_t size=0;oscheck(set(0,&bytes,&size),"Parameter sets");
        if(key)for(size_t i=0,n=sets;i<n;++i){oscheck(set(i,&bytes,&size),"Parameter sets");unit.insert(unit.end(),start,start+4);unit.insert(unit.end(),bytes,bytes+size);}
        CMBlockBufferRef block=CMSampleBufferGetDataBuffer(sample);if(!block)throw std::runtime_error("Hardware encoder returned no data");
        const size_t total=CMBlockBufferGetDataLength(block),head=unit.size();
        // Length-prefixed units; with 4-byte prefixes the start codes fit in their place.
        if(prefix!=4)throw std::runtime_error("Unexpected encoder format");
        unit.resize(head+total);oscheck(CMBlockBufferCopyDataBytes(block,0,total,unit.data()+head),"Encoder data");
        for(size_t at=head;at+4<=unit.size();){
            const size_t n=size_t(unit[at])<<24|size_t(unit[at+1])<<16|size_t(unit[at+2])<<8|unit[at+3];
            memcpy(unit.data()+at,start,4);at+=4+n;
        }
        output(unit.data(),unit.size(),CMSampleBufferGetPresentationTimeStamp(sample).value,key);
    }
    void set(CFStringRef key,CFTypeRef value,bool needed=true){
        const OSStatus status=VTSessionSetProperty(session,key,value);
        if(needed&&status!=noErr)throw std::runtime_error("Hardware encoder setting "+std::string([(__bridge NSString*)key UTF8String])+" failed ("+std::to_string(int(status))+")");
    }
    void openEncoder(int fpsN,int fpsD,int bitrate){
        // Low latency rate control: every picture leaves at once and the bit rate holds over a short time (as NVENC "ull").
        NSDictionary* spec=@{(__bridge NSString*)kVTVideoEncoderSpecification_RequireHardwareAcceleratedVideoEncoder:@YES,
            (__bridge NSString*)kVTVideoEncoderSpecification_EnableLowLatencyRateControl:@YES};
        NSDictionary* image=@{(__bridge NSString*)kCVPixelBufferPixelFormatTypeKey:@(kCVPixelFormatType_420YpCbCr8BiPlanarVideoRange),
            (__bridge NSString*)kCVPixelBufferWidthKey:@(ow),(__bridge NSString*)kCVPixelBufferHeightKey:@(oh),
            (__bridge NSString*)kCVPixelBufferIOSurfacePropertiesKey:@{},(__bridge NSString*)kCVPixelBufferMetalCompatibilityKey:@YES};
        oscheck(VTCompressionSessionCreate(nullptr,ow,oh,hevc?kCMVideoCodecType_HEVC:kCMVideoCodecType_H264,(__bridge CFDictionaryRef)spec,
            (__bridge CFDictionaryRef)image,nullptr,encoded,this,&session),"Opening the hardware encoder");
        set(kVTCompressionPropertyKey_ProfileLevel,hevc?kVTProfileLevel_HEVC_Main_AutoLevel:kVTProfileLevel_H264_High_AutoLevel);
        set(kVTCompressionPropertyKey_RealTime,kCFBooleanTrue);
        set(kVTCompressionPropertyKey_AllowFrameReordering,kCFBooleanFalse);
        set(kVTCompressionPropertyKey_AverageBitRate,(__bridge CFNumberRef)@(bitrate));
        set(kVTCompressionPropertyKey_ExpectedFrameRate,(__bridge CFNumberRef)@(double(fpsN)/fpsD));
        // Joins and loss recovery ask for keyframes; otherwise one a minute, as on Windows.
        set(kVTCompressionPropertyKey_MaxKeyFrameInterval,(__bridge CFNumberRef)@(std::max(1,fpsN/fpsD)*60));
        set(kVTCompressionPropertyKey_MaxKeyFrameIntervalDuration,(__bridge CFNumberRef)@60);
        set(kVTCompressionPropertyKey_PrioritizeEncodingSpeedOverQuality,kCFBooleanFalse,false);
        if(!hevc)set(kVTCompressionPropertyKey_H264EntropyMode,kVTH264EntropyMode_CABAC,false);
        set(kVTCompressionPropertyKey_ColorPrimaries,kCVImageBufferColorPrimaries_ITU_R_709_2);
        set(kVTCompressionPropertyKey_TransferFunction,kCVImageBufferTransferFunction_ITU_R_709_2);
        set(kVTCompressionPropertyKey_YCbCrMatrix,kCVImageBufferYCbCrMatrix_ITU_R_709_2);
        oscheck(VTCompressionSessionPrepareToEncodeFrames(session),"Preparing the hardware encoder");
        NSDictionary* count=@{(__bridge NSString*)kCVPixelBufferPoolMinimumBufferCountKey:@4};
        oscheck(CVPixelBufferPoolCreate(nullptr,(__bridge CFDictionaryRef)count,(__bridge CFDictionaryRef)image,&pool),"Picture pool");
    }
    void release(){
        if(worker.joinable()){{std::lock_guard lock(jobMutex);stopping=true;}jobChange.notify_all();worker.join();}
        if(session){VTCompressionSessionCompleteFrames(session,kCMTimeInvalid);VTCompressionSessionInvalidate(session);CFRelease(session);session=nullptr;}
        if(pool){CVPixelBufferPoolRelease(pool);pool=nullptr;}
        if(cache){CFRelease(cache);cache=nullptr;}
    }
public:
    GpuVideo(int width,int height,int outWidth,int outHeight,int fpsN,int fpsD,int bitrate,int colorSpace,bool useHevc,Output sink)
        :sw(width),sh(height),ow(outWidth),oh(outHeight),hevc(useHevc),output(std::move(sink)){
        // OMT enum values are 601 and 709; undefined SD follows BT.601.
        matrix=colorSpace==601||(colorSpace==0&&sh<=576);
        device=MTLCreateSystemDefaultDevice();if(!device)throw std::runtime_error("No Metal GPU");
        adapterName=device.name.UTF8String;queue=[device newCommandQueue];
        NSError* problem=nil;id<MTLLibrary> library=[device newLibraryWithSource:@(nv12Shader) options:nil error:&problem];
        if(library)pipeline=[device newComputePipelineStateWithFunction:[library newFunctionWithName:@"nv12"] error:&problem];
        if(!pipeline)throw std::runtime_error(std::string("Metal shader: ")+(problem?problem.localizedDescription.UTF8String:"unknown"));
        try{
            oscheck(CVMetalTextureCacheCreate(nullptr,nullptr,device,nullptr,&cache),"Metal texture cache");
            openEncoder(fpsN,fpsD,bitrate);
            worker=std::thread([this]{work();});
        }catch(...){release();throw;}
    }
    ~GpuVideo(){release();}
    GpuVideo(const GpuVideo&)=delete;
    GpuVideo& operator=(const GpuVideo&)=delete;

    // Encoder delay so far, for the log.
    std::string report()const{const int64_t n=std::max<int64_t>(1,pictures);char text[200];
        snprintf(text,sizeof text,"%lld pictures, encoder delay %.1f ms, longest %.1f ms; copy %.1f, GPU %.1f, waiting %.1f ms",(long long)pictures,double(delaySum)/n/1000,double(delayMax)/1000,copyUs/1000./n,gpuUs/1000./n,waitUs/1000./n);return text;}

    // data=nullptr: another field of the picture sent last. field: -1 whole picture, 0 top lines, 1 bottom lines.
    // The encoded picture arrives at the sink on a thread of the encoder.
    void encode(const uint8_t* data,int stride,int64_t pts,bool key,int field){@autoreleasepool{
        {std::lock_guard lock(errorMutex);if(!error.empty())throw std::runtime_error(error);}
        int64_t t0=now();
        if(data){
            const size_t size=size_t(sw)*2*sh;slot=(slot+1)%SLOTS;
            if(!uploads[slot])uploads[slot]=[device newBufferWithLength:size options:MTLResourceStorageModeShared|MTLResourceCPUCacheModeWriteCombined];
            if(!uploads[slot])throw std::bad_alloc();
            auto to=(uint8_t*)uploads[slot].contents;
            if(stride==sw*2)memcpy(to,data,size);else for(int y=0;y<sh;++y)memcpy(to+size_t(y)*sw*2,data+size_t(y)*stride,size_t(sw)*2);
            current=uploads[slot];currentStride=sw*2;
        }
        if(!current)return;
        copyUs+=now()-t0;t0=now();
        CVPixelBufferRef picture=nullptr;oscheck(CVPixelBufferPoolCreatePixelBuffer(nullptr,pool,&picture),"Picture buffer");
        CVMetalTextureRef planes[2]={};
        try{
            id<MTLCommandBuffer> commands=[queue commandBuffer];id<MTLComputeCommandEncoder> pass=[commands computeCommandEncoder];
            [pass setComputePipelineState:pipeline];[pass setBuffer:current offset:0 atIndex:0];
            for(int plane=0;plane<2;++plane){
                const int w=ow/(plane?2:1),h=oh/(plane?2:1);
                oscheck(CVMetalTextureCacheCreateTextureFromImage(nullptr,cache,picture,nullptr,plane?MTLPixelFormatRG8Unorm:MTLPixelFormatR8Unorm,w,h,plane,&planes[plane]),"Picture texture");
                Params p{sw,sh,currentStride,field,plane,matrix,float(double(sw)/w),float(double(sh)/h)};
                [pass setBytes:&p length:sizeof p atIndex:1];[pass setTexture:CVMetalTextureGetTexture(planes[plane]) atIndex:0];
                [pass dispatchThreads:MTLSizeMake(w,h,1) threadsPerThreadgroup:MTLSizeMake(pipeline.threadExecutionWidth,std::max<NSUInteger>(1,pipeline.maxTotalThreadsPerThreadgroup/pipeline.threadExecutionWidth/2),1)];
            }
            [pass endEncoding];[commands commit];[commands waitUntilCompleted];
            if(commands.status!=MTLCommandBufferStatusCompleted)throw std::runtime_error("Metal: "+std::string(commands.error?commands.error.localizedDescription.UTF8String:"failed"));
            gpuUs+=now()-t0;t0=now();
            CVBufferSetAttachment(picture,kCVImageBufferColorPrimariesKey,kCVImageBufferColorPrimaries_ITU_R_709_2,kCVAttachmentMode_ShouldPropagate);
            CVBufferSetAttachment(picture,kCVImageBufferTransferFunctionKey,kCVImageBufferTransferFunction_ITU_R_709_2,kCVAttachmentMode_ShouldPropagate);
            CVBufferSetAttachment(picture,kCVImageBufferYCbCrMatrixKey,kCVImageBufferYCbCrMatrix_ITU_R_709_2,kCVAttachmentMode_ShouldPropagate);
        }catch(...){for(auto t:planes)if(t)CFRelease(t);CVPixelBufferRelease(picture);throw;}
        for(auto t:planes)if(t)CFRelease(t);
        hand(picture,pts,key); // releases it
        waitUs+=now()-t0;
    }}
};
