// NDI runtime loaded at run time (not bundled; it comes with NDI Tools). The structures follow the NDI SDK (NDIlib_*_t)
// and are declared here so no SDK header is needed. Same as the Windows file, reduced to finding and receiving.
#pragma once
#include <dlfcn.h>
#include <unistd.h>
#include <cstdint>
#include <cstdlib>
#include <stdexcept>
#include <string>
#include <vector>

namespace ndi {
struct VideoFrame {
    int width, height;
    uint32_t fourcc;
    int rateN, rateD;
    float aspect;
    int formatType; // 1 progressive, 0 interleaved (woven fields), 2/3 single field
    int64_t timecode;
    uint8_t* data;
    int stride;
    const char* metadata;
    int64_t timestamp;
};
struct AudioFrame {
    int sampleRate, channels, samples;
    int64_t timecode;
    float* data;
    int channelStride;
    const char* metadata;
    int64_t timestamp;
};
struct Source { const char* name; const char* url; };
struct FindSettings { bool showLocal; const char* groups; const char* extraIps; };
struct RecvSettings { Source source; int colorFormat; int bandwidth; bool allowFields; const char* name; };

constexpr int colorFormatFastest = 100; // UYVY, or UYVA when there is alpha
constexpr int bandwidthHighest = 100;

class Runtime {
    void* library = nullptr;
    template <class F> void bind(F& target, const char* name) {
        target = reinterpret_cast<F>(dlsym(library, name));
        if (!target) throw std::runtime_error(std::string("NDI runtime lacks ") + name);
    }
    static void* open() {
        std::vector<std::string> paths;
        for (const char* variable : {"NDI_RUNTIME_DIR_V6", "NDI_RUNTIME_DIR_V5"})
            if (const char* folder = getenv(variable); folder && *folder) paths.push_back(std::string(folder) + "/libndi.dylib");
        for (const char* path : {"/usr/local/lib/libndi.dylib", "/Library/NDI SDK for Apple/lib/macOS/libndi.dylib",
                 "/Applications/NDI Scan Converter.app/Contents/Frameworks/libndi.dylib",
                 "/Applications/NDI Video Monitor.app/Contents/Frameworks/libndi_advanced.dylib",
                 "/Applications/NDI Test Patterns.app/Contents/Frameworks/libndi_advanced.dylib",
                 "/Applications/NDI Discovery.app/Contents/Frameworks/libndi_advanced.dylib"}) paths.push_back(path);
        std::string problem;
        for (const auto& path : paths) {
            if (access(path.c_str(), R_OK) != 0) continue;
            if (void* handle = dlopen(path.c_str(), RTLD_NOW | RTLD_LOCAL)) return handle;
            problem = dlerror();
        }
        if (!problem.empty()) throw std::runtime_error("NDI runtime could not be loaded");
        throw std::runtime_error("NDI runtime not found: install NDI Tools from https://ndi.video/tools/");
    }

public:
    bool (*initialize)() = nullptr;
    void (*destroyLibrary)() = nullptr;
    void* (*findCreate)(const FindSettings*) = nullptr;
    void (*findDestroy)(void*) = nullptr;
    bool (*findWait)(void*, uint32_t) = nullptr;
    const Source* (*findSources)(void*, uint32_t*) = nullptr;
    void* (*recvCreate)(const RecvSettings*) = nullptr;
    void (*recvDestroy)(void*) = nullptr;
    int (*recvCapture)(void*, VideoFrame*, AudioFrame*, void*, uint32_t) = nullptr; // 1 video, 2 audio
    void (*freeVideo)(void*, VideoFrame*) = nullptr;
    void (*freeAudio)(void*, AudioFrame*) = nullptr;

    // The library stays loaded until the process ends.
    Runtime() : library(open()) {
        bind(initialize, "NDIlib_initialize");
        bind(findCreate, "NDIlib_find_create_v2");
        bind(findDestroy, "NDIlib_find_destroy");
        bind(findWait, "NDIlib_find_wait_for_sources");
        bind(findSources, "NDIlib_find_get_current_sources");
        bind(recvCreate, "NDIlib_recv_create_v3");
        bind(recvDestroy, "NDIlib_recv_destroy");
        bind(recvCapture, "NDIlib_recv_capture_v2");
        bind(freeVideo, "NDIlib_recv_free_video_v2");
        bind(freeAudio, "NDIlib_recv_free_audio_v2");
        if (!initialize()) throw std::runtime_error("NDI initialization failed");
        bind(destroyLibrary, "NDIlib_destroy");
    }
    ~Runtime() { if (destroyLibrary) destroyLibrary(); }
    Runtime(const Runtime&) = delete;
    Runtime& operator=(const Runtime&) = delete;
};

// Names of the NDI sources currently visible (waits up to `seconds` for the first ones).
inline std::vector<std::string> findNdiSources(Runtime& runtime, int seconds) {
    FindSettings settings{true, nullptr, nullptr};
    void* finder = runtime.findCreate(&settings);
    if (!finder) throw std::runtime_error("NDI search could not start");
    std::vector<std::string> names;
    for (int attempt = 0; attempt < seconds; ++attempt) {
        runtime.findWait(finder, 1000);
        uint32_t count = 0;
        const Source* sources = runtime.findSources(finder, &count);
        names.clear();
        for (uint32_t i = 0; i < count; ++i) names.emplace_back(sources[i].name);
    }
    runtime.findDestroy(finder);
    return names;
}
} // namespace ndi
