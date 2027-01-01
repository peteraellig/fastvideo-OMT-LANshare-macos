// The Mac side of window_darwin.go: window with a WKWebView, Dock icon and menu.
#import <Cocoa/Cocoa.h>
#import <WebKit/WebKit.h>
#include "_cgo_export.h"
#include "update_window.h"

static NSString *newVersion, *newPage, *updateSettings; // a newer version, nil without one
static NSString *pageURL, *programTitle, *programVersion, *testScript;
static BOOL invisible;
static int pageHeight;
static NSWindow *window;
static WKWebView *webView;

static BOOL isOwnPage(NSURL *url) { // any port: the settings can change it
	return [url.host isEqualToString:@"localhost"] || [url.scheme isEqualToString:@"about"];
}

@interface LanDelegate : NSObject <NSApplicationDelegate, NSWindowDelegate, WKUIDelegate, WKNavigationDelegate, WKScriptMessageHandler>
@end

@implementation LanDelegate

- (void)applicationDidFinishLaunching:(NSNotification *)n {
	// As large as the window of the Windows version inside; fixed size.
	CGFloat most = NSScreen.mainScreen.visibleFrame.size.height - 32;
	NSRect frame = NSMakeRect(0, 0, 804, MIN(pageHeight, most));
	window = [[NSWindow alloc] initWithContentRect:frame
		styleMask:NSWindowStyleMaskTitled | NSWindowStyleMaskClosable | NSWindowStyleMaskMiniaturizable
		backing:NSBackingStoreBuffered defer:NO];
	window.title = programTitle;
	window.releasedWhenClosed = NO;
	window.delegate = self;
	window.appearance = [NSAppearance appearanceNamed:NSAppearanceNameDarkAqua];
	window.backgroundColor = [NSColor colorWithSRGBRed:0x11 / 255.0 green:0x19 / 255.0 blue:0x23 / 255.0 alpha:1];
	// "Watch on this Mac" can fill the screen.
	window.collectionBehavior = NSWindowCollectionBehaviorFullScreenNone;
	[window center];

	WKWebViewConfiguration *cfg = [[WKWebViewConfiguration alloc] init];
	cfg.mediaTypesRequiringUserActionForPlayback = WKAudiovisualMediaTypeNone;
	cfg.preferences.elementFullscreenEnabled = YES;
	[cfg.userContentController addScriptMessageHandler:self name:@"test"];
	[cfg.userContentController addScriptMessageHandler:self name:@"pointer"];
	if (testScript) {
		[cfg.userContentController addUserScript:[[WKUserScript alloc] initWithSource:testScript
			injectionTime:WKUserScriptInjectionTimeAtDocumentEnd forMainFrameOnly:YES]];
	}
	webView = [[WKWebView alloc] initWithFrame:window.contentView.bounds configuration:cfg];
	webView.autoresizingMask = NSViewWidthSizable | NSViewHeightSizable;
	webView.UIDelegate = self;
	webView.navigationDelegate = self;
	webView.underPageBackgroundColor = window.backgroundColor;
	[webView setValue:@NO forKey:@"drawsBackground"]; // no white flash before the page draws
	[window.contentView addSubview:webView];
	[self load];
	if (invisible) {
		window.alphaValue = 0;
		window.ignoresMouseEvents = YES;
		[window orderBack:nil];
		return;
	}
	[window makeKeyAndOrderFront:nil];
	[NSApp activateIgnoringOtherApps:YES];
}

- (void)load { [webView loadRequest:[NSURLRequest requestWithURL:[NSURL URLWithString:pageURL]]]; }
- (void)showUpdate:(id)sender { updateShow(programTitle, programVersion, newVersion, newPage, updateSettings, NO, !invisible); }
- (BOOL)validateMenuItem:(NSMenuItem *)item { return item.action != @selector(showUpdate:) || newVersion; }
- (void)showWindow:(id)sender {
	[window makeKeyAndOrderFront:nil];
	[NSApp activateIgnoringOtherApps:YES];
}
- (void)openInBrowser:(id)sender { if (webView.URL) [[NSWorkspace sharedWorkspace] openURL:webView.URL]; }
- (void)reload:(id)sender { if (webView.URL) [webView reload]; else [self load]; }

- (BOOL)applicationShouldHandleReopen:(NSApplication *)app hasVisibleWindows:(BOOL)flag { [self showWindow:nil]; return NO; }
- (NSApplicationTerminateReply)applicationShouldTerminate:(NSApplication *)app { goStopped(); return NSTerminateNow; }
- (BOOL)windowShouldClose:(NSWindow *)sender { [NSApp terminate:self]; return NO; }

- (void)webViewWebContentProcessDidTerminate:(WKWebView *)wv { [wv reload]; } // it would stay empty
- (void)webView:(WKWebView *)wv didFailProvisionalNavigation:(WKNavigation *)n withError:(NSError *)error {
	if (error.code == NSURLErrorCancelled || error.code == 102) return; // replaced by another page or opened in the browser
	dispatch_after(dispatch_time(DISPATCH_TIME_NOW, NSEC_PER_SEC), dispatch_get_main_queue(), ^{ [self load]; });
}

// Links to other sites open in the browser; the program's own pages stay here.
- (WKWebView *)webView:(WKWebView *)wv createWebViewWithConfiguration:(WKWebViewConfiguration *)cfg
	forNavigationAction:(WKNavigationAction *)action windowFeatures:(WKWindowFeatures *)features {
	if (action.request.URL) [[NSWorkspace sharedWorkspace] openURL:action.request.URL];
	return nil;
}
- (void)webView:(WKWebView *)wv decidePolicyForNavigationAction:(WKNavigationAction *)action
	decisionHandler:(void (^)(WKNavigationActionPolicy))decide {
	NSURL *url = action.request.URL;
	if (action.targetFrame.isMainFrame && url && !isOwnPage(url)) {
		[[NSWorkspace sharedWorkspace] openURL:url];
		decide(WKNavigationActionPolicyCancel);
		return;
	}
	decide(WKNavigationActionPolicyAllow);
}
- (void)userContentController:(WKUserContentController *)c didReceiveScriptMessage:(WKScriptMessage *)message {
	if ([message.name isEqualToString:@"pointer"]) {
		// WebKit applies a new pointer only at the next move; this hides it at once, until the mouse moves.
		// Full screen is a window of its own, so the window under the mouse decides.
		NSInteger under = [NSWindow windowNumberAtPoint:NSEvent.mouseLocation belowWindowWithWindowNumber:0];
		if (NSApp.active && [NSApp windowWithWindowNumber:under]) [NSCursor setHiddenUntilMouseMoves:YES];
		return;
	}
	NSString *text = [message.body description];
	if (testScript) goTestResult((char *)text.UTF8String);
	if (testScript && [text isEqualToString:@"!quit"]) [NSApp terminate:nil];
}
@end

static NSMenu *submenu(NSMenu *bar, NSString *title) {
	NSMenuItem *item = [[NSMenuItem alloc] init];
	item.submenu = [[NSMenu alloc] initWithTitle:title];
	[bar addItem:item];
	return item.submenu;
}

static NSMenu *mainMenu(id target) {
	NSMenu *bar = [[NSMenu alloc] init];
	NSMenu *app = submenu(bar, programTitle);
	[app addItemWithTitle:[@"About " stringByAppendingString:programTitle] action:@selector(orderFrontStandardAboutPanel:) keyEquivalent:@""];
	[app addItemWithTitle:@"Update…" action:@selector(showUpdate:) keyEquivalent:@""].target = target; // grey without a newer version
	[app addItem:[NSMenuItem separatorItem]];
	[app addItemWithTitle:[@"Hide " stringByAppendingString:programTitle] action:@selector(hide:) keyEquivalent:@"h"];
	[app addItem:[NSMenuItem separatorItem]];
	[app addItemWithTitle:[@"Quit " stringByAppendingString:programTitle] action:@selector(terminate:) keyEquivalent:@"q"];
	NSMenu *edit = submenu(bar, @"Edit"); // without it Cmd-C/V/X/A do nothing in the fields
	[edit addItemWithTitle:@"Undo" action:@selector(undo:) keyEquivalent:@"z"];
	[edit addItemWithTitle:@"Redo" action:@selector(redo:) keyEquivalent:@"Z"];
	[edit addItem:[NSMenuItem separatorItem]];
	[edit addItemWithTitle:@"Cut" action:@selector(cut:) keyEquivalent:@"x"];
	[edit addItemWithTitle:@"Copy" action:@selector(copy:) keyEquivalent:@"c"];
	[edit addItemWithTitle:@"Paste" action:@selector(paste:) keyEquivalent:@"v"];
	[edit addItemWithTitle:@"Select All" action:@selector(selectAll:) keyEquivalent:@"a"];
	NSMenu *view = submenu(bar, @"View");
	[view addItemWithTitle:@"Reload" action:@selector(reload:) keyEquivalent:@"r"].target = target;
	[view addItemWithTitle:@"Open in Browser" action:@selector(openInBrowser:) keyEquivalent:@"b"].target = target;
	NSMenu *win = submenu(bar, @"Window");
	[win addItemWithTitle:@"Minimize" action:@selector(performMiniaturize:) keyEquivalent:@"m"];
	[win addItemWithTitle:@"Show Window" action:@selector(showWindow:) keyEquivalent:@"0"].target = target;
	NSApp.windowsMenu = win;
	return bar;
}

static LanDelegate *delegate;
static id<NSObject> activity; // App Nap would slow the network of a window in the background

void lanRun(const char *url, const char *title, const char *version, const char *script, int hidden, int height) {
	pageHeight = height;
	@autoreleasepool {
		pageURL = @(url);
		programTitle = @(title);
		programVersion = @(version);
		testScript = script ? @(script) : nil;
		invisible = hidden != 0;
		[NSApplication sharedApplication];
		[NSApp setActivationPolicy:invisible ? NSApplicationActivationPolicyAccessory : NSApplicationActivationPolicyRegular];
		activity = [[NSProcessInfo processInfo] beginActivityWithOptions:NSActivityUserInitiatedAllowingIdleSystemSleep | NSActivityLatencyCritical
			reason:@"live video for the network"];
		delegate = [[LanDelegate alloc] init];
		NSApp.delegate = delegate;
		NSApp.mainMenu = mainMenu(delegate);
		[NSApp run];
	}
}

void lanAlert(const char *title, const char *text) {
	@autoreleasepool {
		[NSApplication sharedApplication];
		[NSApp setActivationPolicy:NSApplicationActivationPolicyRegular];
		[NSApp activateIgnoringOtherApps:YES];
		NSAlert *a = [[NSAlert alloc] init];
		a.messageText = @(title);
		a.informativeText = @(text);
		[a runModal];
	}
}

// A newer version is known (empty: none). At the start its window comes by itself, later it waits in the menu.
void lanUpdate(const char *version, const char *page, const char *settings, int atStart) {
	@autoreleasepool {
		NSString *v = @(version), *p = @(page), *s = @(settings);
		dispatch_async(dispatch_get_main_queue(), ^{
			newVersion = v.length ? v : nil;
			newPage = p;
			updateSettings = s;
			if (newVersion && atStart) updateShow(programTitle, programVersion, newVersion, newPage, updateSettings, YES, !invisible);
			if (testScript && updateWindow) goTestResult((char *)updateWindow.panel.title.UTF8String);
		});
	}
}

void lanActivate(int pid) {
	@autoreleasepool { [[NSRunningApplication runningApplicationWithProcessIdentifier:pid] activateWithOptions:NSApplicationActivateAllWindows]; }
}
