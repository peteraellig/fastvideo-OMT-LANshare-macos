// The floating window that announces a newer version. The same file is in fastvideo-omt-lanshare/server and fastvideo-sdi-io-omt/native.
// It does not take the keyboard from another program and stops nothing; the download is opened in the browser.
// "Ask at program start" is kept in `settings`: {"ask":true}.
#import <Cocoa/Cocoa.h>

@interface FVUpdateWindow : NSObject
@property(strong) NSPanel* panel;
@property(copy) NSString* page;
@property(copy) NSString* settings;
@end

@implementation FVUpdateWindow
- (void)load:(id)sender { [NSWorkspace.sharedWorkspace openURL:[NSURL URLWithString:self.page]]; [self.panel close]; }
- (void)later:(id)sender { [self.panel close]; }
- (void)ask:(NSButton*)box {
	NSString* text = box.state == NSControlStateValueOn ? @"{\"ask\":true}" : @"{\"ask\":false}";
	if (![text writeToFile:self.settings atomically:YES encoding:NSUTF8StringEncoding error:nil]) NSBeep();
}
@end

static FVUpdateWindow* updateWindow;

static BOOL updateAsk(NSString* settings) {
	NSData* data = [NSData dataWithContentsOfFile:settings];
	id content = data ? [NSJSONSerialization JSONObjectWithData:data options:0 error:nil] : nil;
	id ask = [content isKindOfClass:NSDictionary.class] ? content[@"ask"] : nil;
	return ![ask isKindOfClass:NSNumber.class] || [ask boolValue];
}

static NSTextField* updateText(NSString* text, CGFloat size, NSFontWeight weight, NSRect frame, NSView* into) {
	NSTextField* t = [NSTextField wrappingLabelWithString:text];
	t.font = [NSFont systemFontOfSize:size weight:weight];
	t.textColor = NSColor.whiteColor;
	t.selectable = NO;
	t.frame = frame;
	[into addSubview:t];
	return t;
}

// Main thread. atStart: only if the user wants to be asked. visible = NO builds it without showing it (tests).
static void updateShow(NSString* program, NSString* current, NSString* version, NSString* page, NSString* settings, BOOL atStart, BOOL visible) {
	if (atStart && !updateAsk(settings)) return;
	[updateWindow.panel close];
	FVUpdateWindow* u = updateWindow = [[FVUpdateWindow alloc] init];
	u.page = page;
	u.settings = settings;
	const CGFloat w = 460, h = 168;
	NSPanel* p = u.panel = [[NSPanel alloc] initWithContentRect:NSMakeRect(0, 0, w, h)
		styleMask:NSWindowStyleMaskTitled | NSWindowStyleMaskClosable | NSWindowStyleMaskUtilityWindow | NSWindowStyleMaskNonactivatingPanel
		backing:NSBackingStoreBuffered defer:NO];
	p.title = [@"Update · " stringByAppendingString:program];
	p.releasedWhenClosed = NO;
	p.level = NSFloatingWindowLevel;
	p.hidesOnDeactivate = NO;
	p.becomesKeyOnlyIfNeeded = YES;
	p.collectionBehavior = NSWindowCollectionBehaviorCanJoinAllSpaces | NSWindowCollectionBehaviorFullScreenAuxiliary;
	p.appearance = [NSAppearance appearanceNamed:NSAppearanceNameDarkAqua];
	p.backgroundColor = [NSColor colorWithSRGBRed:0x0b / 255.0 green:0x25 / 255.0 blue:0x47 / 255.0 alpha:1];
	NSView* v = p.contentView;
	updateText([NSString stringWithFormat:@"New version %@", version], 20, NSFontWeightBold, NSMakeRect(20, h - 46, w - 40, 28), v);
	updateText([NSString stringWithFormat:@"%@ · you have version %@", program, current], 13, NSFontWeightSemibold, NSMakeRect(20, h - 70, w - 40, 20), v);
	updateText(@"Download opens the page with the new version in the browser. The program goes on running, your settings stay.", 13, NSFontWeightRegular, NSMakeRect(20, h - 112, w - 40, 36), v);
	NSButton* box = [NSButton checkboxWithTitle:@"Ask at program start" target:u action:@selector(ask:)];
	box.state = updateAsk(settings) ? NSControlStateValueOn : NSControlStateValueOff;
	box.frame = NSMakeRect(20, 20, 190, 20);
	[v addSubview:box];
	NSButton* load = [NSButton buttonWithTitle:@"Download" target:u action:@selector(load:)];
	NSButton* later = [NSButton buttonWithTitle:@"Later" target:u action:@selector(later:)];
	load.keyEquivalent = @"\r";
	later.keyEquivalent = @"\033";
	load.frame = NSMakeRect(w - 20 - 110, 14, 110, 32);
	later.frame = NSMakeRect(w - 20 - 110 - 100, 14, 92, 32);
	[v addSubview:later];
	[v addSubview:load];
	const NSRect area = NSScreen.mainScreen.visibleFrame;
	[p setFrameOrigin:NSMakePoint(NSMaxX(area) - p.frame.size.width - 20, NSMaxY(area) - p.frame.size.height - 20)];
	if (visible) [p orderFrontRegardless];
}
