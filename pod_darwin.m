#import <Cocoa/Cocoa.h>
#import <WebKit/WebKit.h>
#include "_cgo_export.h"

static const CGFloat barHeight = 36;
static const CGFloat pad = 4;
static const CGFloat controlHeight = 24;
static const CGFloat buttonWidth = 32;

@interface MacPod : NSObject <NSApplicationDelegate, NSTextFieldDelegate, WKNavigationDelegate, WKUIDelegate>
@property(strong) NSWindow *window;
@property(strong) NSTextField *urlBar;
@property(strong) WKWebView *web;
@property(strong) NSURL *pageURL;
@property(copy) NSString *cookies;
@property BOOL saveHistory;
@property BOOL typing;
@property BOOL submitting;
@end

static MacPod *pod;

static NSString *text(const char *s) {
	return [NSString stringWithUTF8String:s] ?: @"";
}

static char *chars(NSString *s) {
	return (char *)(s ?: @"").UTF8String;
}

static BOOL sameOrigin(NSURL *a, NSURL *b) {
	return [a.scheme ?: @"" isEqualToString:b.scheme ?: @""] &&
		[a.host ?: @"" isEqualToString:b.host ?: @""] &&
		[a.port ?: @0 isEqualToNumber:b.port ?: @0];
}

static void wipeVisitedSites(void) {
	NSString *app = NSBundle.mainBundle.bundleIdentifier ?: NSProcessInfo.processInfo.processName;
	NSURL *data = [[NSFileManager.defaultManager URLsForDirectory:NSLibraryDirectory inDomains:NSUserDomainMask].firstObject
		URLByAppendingPathComponent:[NSString stringWithFormat:@"WebKit/%@/WebsiteData", app]];
	for (NSString *name in @[ @"ResourceLoadStatistics", @"IsolatedSites", @"EnhancedSecurity", @"SearchHistory" ]) {
		[NSFileManager.defaultManager removeItemAtURL:[data URLByAppendingPathComponent:name] error:nil];
	}
}

static void wipeSavedCookies(void) {
	[WKWebsiteDataStore.defaultDataStore removeDataOfTypes:[NSSet setWithObject:WKWebsiteDataTypeCookies]
	                                         modifiedSince:NSDate.distantPast
	                                     completionHandler:^{}];
}

@implementation MacPod

- (void)buildMenu {
	NSMenu *app = [NSMenu new];
	[app addItemWithTitle:@"Quit Dolphin" action:@selector(terminate:) keyEquivalent:@"q"];

	NSMenu *edit = [[NSMenu alloc] initWithTitle:@"Edit"];
	[edit addItemWithTitle:@"Undo" action:@selector(undo:) keyEquivalent:@"z"];
	[edit addItemWithTitle:@"Redo" action:@selector(redo:) keyEquivalent:@"Z"];
	[edit addItem:NSMenuItem.separatorItem];
	[edit addItemWithTitle:@"Cut" action:@selector(cut:) keyEquivalent:@"x"];
	[edit addItemWithTitle:@"Copy" action:@selector(copy:) keyEquivalent:@"c"];
	[edit addItemWithTitle:@"Paste" action:@selector(paste:) keyEquivalent:@"v"];
	[edit addItemWithTitle:@"Select All" action:@selector(selectAll:) keyEquivalent:@"a"];

	NSMenu *bar = [NSMenu new];
	for (NSMenu *menu in @[ app, edit ]) {
		[bar addItemWithTitle:menu.title action:nil keyEquivalent:@""].submenu = menu;
	}
	NSApp.mainMenu = bar;
}

- (void)buildWindow {
	self.window = [[NSWindow alloc]
		initWithContentRect:NSMakeRect(0, 0, 1200, 800)
		          styleMask:NSWindowStyleMaskTitled | NSWindowStyleMaskClosable |
		                    NSWindowStyleMaskMiniaturizable | NSWindowStyleMaskResizable
		            backing:NSBackingStoreBuffered
		              defer:NO];
	self.window.releasedWhenClosed = NO;
	self.window.restorable = NO;
	self.window.tabbingMode = NSWindowTabbingModeDisallowed;
	self.window.contentMinSize = NSMakeSize(320, 200);
	[self.window center];

	NSView *content = self.window.contentView;
	CGFloat width = content.bounds.size.width;
	CGFloat webHeight = content.bounds.size.height - barHeight;
	CGFloat y = webHeight + (barHeight - controlHeight) / 2;
	CGFloat x = pad;

	NSArray *labels = @[ @"<", @">", @"↻" ];
	SEL actions[] = { @selector(back), @selector(forward), @selector(reload) };
	for (NSUInteger i = 0; i < labels.count; i++) {
		NSButton *button = [NSButton buttonWithTitle:labels[i] target:self action:actions[i]];
		button.bezelStyle = NSBezelStyleToolbar;
		button.frame = NSMakeRect(x, y, buttonWidth, controlHeight);
		button.autoresizingMask = NSViewMinYMargin;
		[content addSubview:button];
		x += buttonWidth + pad;
	}

	self.urlBar = [[NSTextField alloc] initWithFrame:NSMakeRect(x, y, width - x - pad, controlHeight)];
	self.urlBar.autoresizingMask = NSViewWidthSizable | NSViewMinYMargin;
	self.urlBar.bezelStyle = NSTextFieldRoundedBezel;
	self.urlBar.font = [NSFont systemFontOfSize:13];
	self.urlBar.automaticTextCompletionEnabled = NO;
	self.urlBar.cell.usesSingleLineMode = YES;
	self.urlBar.cell.scrollable = YES;
	self.urlBar.cell.sendsActionOnEndEditing = NO;
	self.urlBar.delegate = self;
	self.urlBar.target = self;
	self.urlBar.action = @selector(submit);
	[content addSubview:self.urlBar];

	self.web = [[WKWebView alloc] initWithFrame:NSMakeRect(0, 0, width, webHeight)
	                              configuration:[self webConfiguration]];
	self.web.autoresizingMask = NSViewWidthSizable | NSViewHeightSizable;
	self.web.allowsBackForwardNavigationGestures = YES;
	self.web.allowsMagnification = YES;
	self.web.navigationDelegate = self;
	self.web.UIDelegate = self;
	[self.web addObserver:self forKeyPath:@"URL" options:0 context:nil];
	[self.web addObserver:self forKeyPath:@"title" options:0 context:nil];
	[content addSubview:self.web];

	self.window.initialFirstResponder = self.urlBar;
}

- (WKWebViewConfiguration *)webConfiguration {
	WKWebViewConfiguration *config = [WKWebViewConfiguration new];
	config.websiteDataStore = [self.cookies isEqualToString:@"persistent"]
		? WKWebsiteDataStore.defaultDataStore
		: WKWebsiteDataStore.nonPersistentDataStore;
	config.preferences.fraudulentWebsiteWarningEnabled = NO;
	config.preferences.javaScriptCanOpenWindowsAutomatically = NO;
	config.preferences.elementFullscreenEnabled = YES;

	NSString *safari = [[NSBundle bundleWithPath:@"/Applications/Safari.app"]
		objectForInfoDictionaryKey:@"CFBundleShortVersionString"];
	config.applicationNameForUserAgent =
		[NSString stringWithFormat:@"Version/%@ Safari/605.1.15", safari ?: @"18.0"];
	return config;
}

- (void)applicationDidFinishLaunching:(NSNotification *)note {
	[self.window makeKeyAndOrderFront:nil];
	[NSApp activateIgnoringOtherApps:YES];

	if (![self.cookies isEqualToString:@"none"]) {
		podReady();
		return;
	}
	[self.web.configuration.websiteDataStore.httpCookieStore
		setCookiePolicy:WKCookiePolicyDisallow
		completionHandler:^{ podReady(); }];
}

- (BOOL)applicationShouldTerminateAfterLastWindowClosed:(NSApplication *)app {
	return YES;
}

- (void)applicationWillTerminate:(NSNotification *)note {
	if (!self.saveHistory) {
		wipeVisitedSites();
	}
}

- (BOOL)load:(NSString *)address {
	NSURL *url = [NSURL URLWithString:address];
	if (!url) {
		return NO;
	}
	if (url.isFileURL) {
		[self.web loadFileURL:url allowingReadAccessToURL:url.URLByDeletingLastPathComponent];
	} else {
		[self.web loadRequest:[NSURLRequest requestWithURL:url]];
	}
	return YES;
}

- (void)submit {
	self.typing = NO;
	self.submitting = YES;
	podSubmitURL(chars(self.urlBar.stringValue));
	[self focusPage];
	self.submitting = NO;
}

- (void)showPageURL {
	podURLChange(chars(self.pageURL.absoluteString));
}

- (void)focusPage {
	[self.window makeFirstResponder:self.web];
}

- (void)back {
	[self.web goBack];
	[self focusPage];
}

- (void)forward {
	[self.web goForward];
	[self focusPage];
}

- (void)reload {
	[self.web reload];
	[self focusPage];
}

- (void)controlTextDidChange:(NSNotification *)note {
	self.typing = YES;
}

- (void)controlTextDidEndEditing:(NSNotification *)note {
	self.typing = NO;
	BOOL pressedReturn = [note.userInfo[@"NSTextMovement"] integerValue] == NSTextMovementReturn;
	if (!pressedReturn && !self.submitting) {
		[self showPageURL];
	}
}

- (void)observeValueForKeyPath:(NSString *)key ofObject:(id)object change:(NSDictionary *)change context:(void *)context {
	if ([key isEqualToString:@"title"]) {
		podTitleChange(chars(self.web.title));
	} else if (sameOrigin(self.web.URL, self.pageURL)) {
		self.pageURL = self.web.URL;
		[self showPageURL];
	}
}

- (void)webView:(WKWebView *)web didCommitNavigation:(WKNavigation *)navigation {
	self.pageURL = web.URL;
	[self showPageURL];
}

- (void)webView:(WKWebView *)web didFailProvisionalNavigation:(WKNavigation *)navigation withError:(NSError *)error {
	NSURL *url = error.userInfo[NSURLErrorFailingURLErrorKey];
	BOOL showable = [error.domain isEqualToString:NSURLErrorDomain] &&
		error.code != NSURLErrorCancelled && error.code != NSURLErrorUnsupportedURL;
	if (!url || !showable) {
		[self showPageURL];
		return;
	}
	NSString *reason = CFBridgingRelease(CFXMLCreateStringByEscapingEntities(
		NULL, (__bridge CFStringRef)error.localizedDescription, NULL));
	NSString *page = [NSString stringWithFormat:
		@"<meta name=color-scheme content='light dark'><title>Can't open page</title>"
		@"<body style='font:16px system-ui;margin:4em'>%@", reason];
	[web loadSimulatedRequest:[NSURLRequest requestWithURL:url] responseHTMLString:page];
}

- (WKWebView *)webView:(WKWebView *)web
	createWebViewWithConfiguration:(WKWebViewConfiguration *)config
	           forNavigationAction:(WKNavigationAction *)action
	                windowFeatures:(WKWindowFeatures *)features {
	NSURL *url = action.request.URL;
	if ([@[ @"http", @"https", @"file" ] containsObject:url.scheme ?: @""]) {
		[web callAsyncJavaScript:@"window.open(url, '_top')"
		               arguments:@{ @"url" : url.absoluteString }
		                 inFrame:action.sourceFrame
		          inContentWorld:WKContentWorld.defaultClientWorld
		       completionHandler:nil];
	}
	return nil;
}

- (NSAlert *)alert:(NSString *)message from:(WKFrameInfo *)frame {
	NSAlert *alert = [NSAlert new];
	alert.messageText = frame.securityOrigin.host.length ? frame.securityOrigin.host : @"This page";
	alert.informativeText = message;
	[alert addButtonWithTitle:@"OK"];
	return alert;
}

- (void)webView:(WKWebView *)web
	runJavaScriptAlertPanelWithMessage:(NSString *)message
	                  initiatedByFrame:(WKFrameInfo *)frame
	                 completionHandler:(void (^)(void))done {
	[[self alert:message from:frame] beginSheetModalForWindow:self.window
	                                        completionHandler:^(NSModalResponse response) { done(); }];
}

- (void)webView:(WKWebView *)web
	runJavaScriptConfirmPanelWithMessage:(NSString *)message
	                    initiatedByFrame:(WKFrameInfo *)frame
	                   completionHandler:(void (^)(BOOL))done {
	NSAlert *alert = [self alert:message from:frame];
	[alert addButtonWithTitle:@"Cancel"];
	[alert beginSheetModalForWindow:self.window
	              completionHandler:^(NSModalResponse response) { done(response == NSAlertFirstButtonReturn); }];
}

- (void)webView:(WKWebView *)web
	runJavaScriptTextInputPanelWithPrompt:(NSString *)prompt
	                          defaultText:(NSString *)defaultText
	                     initiatedByFrame:(WKFrameInfo *)frame
	                    completionHandler:(void (^)(NSString *))done {
	NSAlert *alert = [self alert:prompt from:frame];
	[alert addButtonWithTitle:@"Cancel"];
	NSTextField *input = [[NSTextField alloc] initWithFrame:NSMakeRect(0, 0, 240, controlHeight)];
	input.stringValue = defaultText ?: @"";
	alert.accessoryView = input;
	alert.window.initialFirstResponder = input;
	[alert beginSheetModalForWindow:self.window
	              completionHandler:^(NSModalResponse response) {
		              done(response == NSAlertFirstButtonReturn ? input.stringValue : nil);
	              }];
}

- (void)webView:(WKWebView *)web
	runOpenPanelWithParameters:(WKOpenPanelParameters *)parameters
	          initiatedByFrame:(WKFrameInfo *)frame
	         completionHandler:(void (^)(NSArray<NSURL *> *))done {
	NSOpenPanel *panel = [NSOpenPanel openPanel];
	panel.allowsMultipleSelection = parameters.allowsMultipleSelection;
	panel.canChooseDirectories = parameters.allowsDirectories;
	[panel beginSheetModalForWindow:self.window
	              completionHandler:^(NSModalResponse response) {
		              done(response == NSModalResponseOK ? panel.URLs : nil);
	              }];
}

@end

void podCreate(const char *cookies, bool saveHistory) {
	[NSApplication sharedApplication];
	NSApp.activationPolicy = NSApplicationActivationPolicyRegular;
	pod = [MacPod new];
	pod.cookies = text(cookies);
	pod.saveHistory = saveHistory;
	NSApp.delegate = pod;
	if (!saveHistory) {
		wipeVisitedSites();
	}
	if (![pod.cookies isEqualToString:@"persistent"]) {
		wipeSavedCookies();
	}
	[pod buildMenu];
	[pod buildWindow];
}

void podRun(void) {
	[NSApp run];
}

bool podLoadURL(const char *url) {
	return [pod load:text(url)];
}

void podBack(void) {
	[pod back];
}

void podForward(void) {
	[pod forward];
}

void podReload(void) {
	[pod reload];
}

void podSetURLBar(const char *s) {
	if (!pod.typing) {
		pod.urlBar.stringValue = text(s);
	}
}

void podSetTitle(const char *s) {
	pod.window.title = text(s);
}
