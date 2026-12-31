#import <Cocoa/Cocoa.h>
#import <WebKit/WebKit.h>
#include "_cgo_export.h"

static const CGFloat barHeight = 36;
static const CGFloat pad = 4;
static const CGFloat controlHeight = 24;
static const CGFloat buttonWidth = 32;
static const CGFloat tabStripHeight = 28;
static const NSTimeInterval newTabClickLifetime = 2;
static const NSUInteger maxRulesPerFilter = 100000;

enum {
	webKitCannotShowURL = 101,
	webKitPolicyCancelled = 102,
	webKitContentBlocked = 104,
	webKitMediaTookOver = 204,
};

@interface TabView : WKWebView
@property int tab;
@property(strong) NSURL *pageURL;
@property BOOL showingError;
@end

@implementation TabView
@end

@interface MacPod : NSObject <NSApplicationDelegate, NSTextFieldDelegate, WKNavigationDelegate,
                             WKUIDelegate, WKScriptMessageHandler>
@property(strong) NSWindow *window;
@property(strong) NSTextField *urlBar;
@property(strong) NSSegmentedControl *tabStrip;
@property(strong) WKWebViewConfiguration *config;
@property(strong) NSMutableDictionary<NSNumber *, TabView *> *tabs;
@property(strong) TabView *web;
@property int lastTab;
@property BOOL openingInBackground;
@property NSTimeInterval newTabClick;
@property(copy) NSString *cookies;
@property BOOL saveHistory;
@property(strong) WKContentRuleListStore *filterStore;
@property(copy) NSString *filterID;
@property(copy) NSArray<NSString *> *blockedDomains;
@property(copy) NSArray<NSString *> *adSites;
@property BOOL ready;
@property BOOL typing;
@property BOOL submitting;
@end

static MacPod *pod;

static NSString *text(const char *s) {
	return [NSString stringWithUTF8String:s] ?: @"";
}

static NSArray<NSString *> *lines(const char *s) {
	NSString *all = text(s);
	return all.length > 0 ? [all componentsSeparatedByString:@"\n"] : @[];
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

	NSMenu *tabs = [[NSMenu alloc] initWithTitle:@"Tabs"];
	NSEventModifierFlags command = NSEventModifierFlagCommand, control = NSEventModifierFlagControl;
	NSEventModifierFlags shift = NSEventModifierFlagShift;
	[self add:@"New Tab" action:@"new_tab" key:@"t" with:command to:tabs];
	[self add:@"Close Tab" action:@"close_tab" key:@"w" with:command to:tabs];
	[self add:@"Reopen Closed Tab" action:@"reopen_tab" key:@"t" with:command | shift to:tabs];
	[tabs addItem:NSMenuItem.separatorItem];
	[self add:@"Next Tab" action:@"next_tab" key:@"\t" with:control to:tabs];
	[self add:@"Previous Tab" action:@"previous_tab" key:@"\t" with:control | shift to:tabs];

	NSMenu *page = [[NSMenu alloc] initWithTitle:@"Page"];
	[self add:@"Address Bar" action:@"focus_url" key:@"l" with:command to:page];
	[self add:@"Reload" action:@"reload" key:@"r" with:command to:page];
	[self add:@"Find" action:@"find" key:@"f" with:command to:page];
	[self add:@"Find Next" action:@"find_next" key:@"g" with:command to:page];

	NSMenu *bar = [NSMenu new];
	for (NSMenu *menu in @[ app, edit, page, tabs ]) {
		[bar addItemWithTitle:menu.title action:nil keyEquivalent:@""].submenu = menu;
	}
	NSApp.mainMenu = bar;
}

- (void)add:(NSString *)title
     action:(NSString *)name
        key:(NSString *)key
       with:(NSEventModifierFlags)modifiers
         to:(NSMenu *)menu {
	NSMenuItem *item = [menu addItemWithTitle:title action:@selector(runAction:) keyEquivalent:key];
	item.keyEquivalentModifierMask = modifiers;
	item.representedObject = name;
	item.target = self;
}

- (void)runAction:(NSMenuItem *)item {
	[self runActionNamed:item.representedObject];
}

- (void)runActionNamed:(NSString *)name {
	if (self.ready && !self.window.attachedSheet) {
		podTabEvent(chars(name), 0);
	}
}

- (void)userContentController:(WKUserContentController *)content
      didReceiveScriptMessage:(WKScriptMessage *)message {
	if (message.webView == self.web && [message.body isKindOfClass:NSString.class]) {
		[self runActionNamed:message.body];
	}
}

- (void)watchNewTabClicks {
	[NSEvent addLocalMonitorForEventsMatchingMask:NSEventMaskLeftMouseUp | NSEventMaskOtherMouseUp
	                                      handler:^NSEvent *(NSEvent *event) {
		BOOL command = (event.modifierFlags & NSEventModifierFlagCommand) != 0;
		if (command || event.type == NSEventTypeOtherMouseUp) {
			self.newTabClick = event.timestamp;
		}
		return event;
	}];
}

- (BOOL)takeNewTabClick {
	BOOL recent = NSProcessInfo.processInfo.systemUptime - self.newTabClick < newTabClickLifetime;
	self.newTabClick = 0;
	return recent;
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
	CGFloat y = content.bounds.size.height - (barHeight + controlHeight) / 2;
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

	CGFloat stripY = content.bounds.size.height - barHeight - tabStripHeight;
	self.tabStrip = [[NSSegmentedControl alloc] initWithFrame:NSMakeRect(pad, stripY, width - 2 * pad, tabStripHeight)];
	self.tabStrip.autoresizingMask = NSViewWidthSizable | NSViewMinYMargin;
	self.tabStrip.trackingMode = NSSegmentSwitchTrackingSelectOne;
	self.tabStrip.segmentDistribution = NSSegmentDistributionFillEqually;
	self.tabStrip.cell.lineBreakMode = NSLineBreakByTruncatingTail;
	self.tabStrip.target = self;
	self.tabStrip.action = @selector(pickTab);
	self.tabStrip.hidden = YES;
	[content addSubview:self.tabStrip];

	self.config = [self webConfiguration];
	self.tabs = [NSMutableDictionary new];
	self.window.initialFirstResponder = self.urlBar;
}

- (NSRect)pageFrame {
	NSRect frame = self.window.contentView.bounds;
	frame.size.height -= barHeight + (self.tabStrip.hidden ? 0 : tabStripHeight);
	return frame;
}

- (TabView *)addTabWithConfiguration:(WKWebViewConfiguration *)config {
	TabView *web = [[TabView alloc] initWithFrame:[self pageFrame] configuration:config];
	web.tab = ++self.lastTab;
	web.hidden = YES;
	web.autoresizingMask = NSViewWidthSizable | NSViewHeightSizable;
	web.allowsBackForwardNavigationGestures = YES;
	web.allowsMagnification = YES;
	web.navigationDelegate = self;
	web.UIDelegate = self;
	[web addObserver:self forKeyPath:@"URL" options:0 context:nil];
	[web addObserver:self forKeyPath:@"title" options:0 context:nil];
	[self.window.contentView addSubview:web];
	self.tabs[@(web.tab)] = web;
	return web;
}

- (void)switchTab:(int)tab {
	TabView *next = self.tabs[@(tab)];
	if (!next || next == self.web) {
		return;
	}
	TabView *previous = self.web;
	self.typing = NO;
	self.web = next;
	next.hidden = NO;
	BOOL blank = !next.pageURL || [next.pageURL.absoluteString isEqualToString:@"about:blank"];
	[self.window makeFirstResponder:blank ? self.urlBar : next];
	previous.hidden = YES;
}

- (void)closeTab:(int)tab {
	TabView *web = self.tabs[@(tab)];
	if (!web) {
		return;
	}
	[web removeObserver:self forKeyPath:@"URL"];
	[web removeObserver:self forKeyPath:@"title"];
	web.navigationDelegate = nil;
	web.UIDelegate = nil;
	[web stopLoading];
	[web removeFromSuperview];
	[self.tabs removeObjectForKey:@(tab)];
	if (self.tabs.count == 0) {
		self.ready = NO;
		self.web = nil;
		[self.window close];
	}
}

- (void)updateTabs:(NSArray<NSString *> *)titles active:(int)active {
	self.tabStrip.segmentCount = titles.count;
	for (NSUInteger i = 0; i < titles.count; i++) {
		[self.tabStrip setLabel:titles[i] forSegment:i];
		[self.tabStrip setToolTip:titles[i] forSegment:i];
	}
	self.tabStrip.selectedSegment = active;

	BOOL hidden = titles.count < 2;
	if (self.tabStrip.hidden != hidden) {
		self.tabStrip.hidden = hidden;
		for (TabView *web in self.tabs.allValues) {
			web.frame = [self pageFrame];
		}
	}
}

- (void)pickTab {
	podTabEvent("picked", (int)self.tabStrip.selectedSegment);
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

	[self applyCookiePolicy:^{
		[self applyFilters:^(BOOL ok) {
			self.ready = YES;
			podReady();
		}];
	}];
}

- (void)applyCookiePolicy:(void (^)(void))done {
	if (![self.cookies isEqualToString:@"none"]) {
		done();
		return;
	}
	[self.config.websiteDataStore.httpCookieStore
		setCookiePolicy:WKCookiePolicyDisallow
		completionHandler:done];
}

- (void)applyFilters:(void (^)(BOOL ok))done {
	NSMutableSet *current = [NSMutableSet new];
	NSMutableArray<WKContentRuleList *> *filters = [NSMutableArray new];
	dispatch_group_t group = dispatch_group_create();
	for (NSUInteger start = 0; start < self.blockedDomains.count; start += maxRulesPerFilter) {
		NSRange range = NSMakeRange(start, MIN(maxRulesPerFilter, self.blockedDomains.count - start));
		NSString *name = [NSString stringWithFormat:@"%@-%lu", self.filterID, start];
		[current addObject:name];
		dispatch_group_enter(group);
		[self filterNamed:name domains:range done:^(WKContentRuleList *filter, NSError *error) {
			if (filter) {
				[filters addObject:filter];
			} else {
				fprintf(stderr, "dolphin: ad blocker error: %s\n", error.localizedDescription.UTF8String);
			}
			dispatch_group_leave(group);
		}];
	}
	dispatch_group_notify(group, dispatch_get_main_queue(), ^{
		if (filters.count > 0 || current.count == 0) {
			WKUserContentController *content = self.config.userContentController;
			[content removeAllContentRuleLists];
			for (WKContentRuleList *filter in filters) {
				[content addContentRuleList:filter];
			}
			[self removeFiltersExcept:current];
		}
		done(filters.count == current.count);
	});
}

- (void)filterNamed:(NSString *)name
            domains:(NSRange)range
               done:(void (^)(WKContentRuleList *, NSError *))done {
	[self.filterStore lookUpContentRuleListForIdentifier:name completionHandler:^(WKContentRuleList *saved, NSError *error) {
		if (saved) {
			done(saved, nil);
			return;
		}
		self.window.title = @"Dolphin — preparing the ad blocker";
		[self.filterStore compileContentRuleListForIdentifier:name
		                               encodedContentRuleList:[self rulesForDomains:range]
		                                    completionHandler:done];
	}];
}

- (NSString *)rulesForDomains:(NSRange)range {
	NSMutableArray *rules = [NSMutableArray arrayWithCapacity:range.length];
	for (NSString *domain in [self.blockedDomains subarrayWithRange:range]) {
		NSString *host = [domain stringByReplacingOccurrencesOfString:@"." withString:@"\\."];
		[rules addObject:@{
			@"trigger" : @{ @"url-filter" : [NSString stringWithFormat:@"^[^:]+://+([^:/]+\\.)?%@[:/]", host] },
			@"action" : @{ @"type" : @"block" }
		}];
	}
	if (self.adSites.count > 0) {
		NSMutableArray *sites = [NSMutableArray new];
		for (NSString *site in self.adSites) {
			[sites addObject:[@"*" stringByAppendingString:site]];
		}
		[rules addObject:@{
			@"trigger" : @{ @"url-filter" : @".*", @"if-domain" : sites },
			@"action" : @{ @"type" : @"ignore-previous-rules" }
		}];
	}
	NSData *json = [NSJSONSerialization dataWithJSONObject:rules options:0 error:nil];
	return [[NSString alloc] initWithData:json encoding:NSUTF8StringEncoding];
}

- (void)removeFiltersExcept:(NSSet *)current {
	[self.filterStore getAvailableContentRuleListIdentifiers:^(NSArray<NSString *> *names) {
		for (NSString *name in names) {
			if (![current containsObject:name]) {
				[self.filterStore removeContentRuleListForIdentifier:name completionHandler:^(NSError *error) {}];
			}
		}
	}];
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
	self.web.showingError = NO;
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
	if (!self.ready) {
		return;
	}
	self.typing = NO;
	self.submitting = YES;
	podSubmitURL(chars(self.urlBar.stringValue));
	[self focusPage];
	self.submitting = NO;
}

- (void)showPageURL:(TabView *)web {
	podURLChange(web.tab, chars(web.pageURL.absoluteString));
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

- (void)find:(NSString *)words {
	[self focusPage];
	TabView *web = self.web;
	[web findString:words
		withConfiguration:[WKFindConfiguration new]
		completionHandler:^(WKFindResult *result) {
			if (result.matchFound) {
				podTitleChange(web.tab, chars(web.title));
			} else if (web == self.web) {
				self.window.title = [NSString stringWithFormat:@"Dolphin — not found: %@", words];
			}
		}];
}

- (void)focusURLBar:(NSString *)start {
	[self.window makeFirstResponder:self.urlBar];
	if (start.length > 0) {
		self.urlBar.currentEditor.string = start;
		self.urlBar.currentEditor.selectedRange = NSMakeRange(start.length, 0);
		self.typing = YES;
	}
}

- (BOOL)control:(NSControl *)control textView:(NSTextView *)editor doCommandBySelector:(SEL)command {
	if (command != @selector(cancelOperation:)) {
		return NO;
	}
	[self focusPage];
	return YES;
}

- (void)controlTextDidChange:(NSNotification *)note {
	self.typing = YES;
}

- (void)controlTextDidEndEditing:(NSNotification *)note {
	self.typing = NO;
	BOOL pressedReturn = [note.userInfo[@"NSTextMovement"] integerValue] == NSTextMovementReturn;
	if (!pressedReturn && !self.submitting) {
		[self showPageURL:self.web];
	}
}

- (void)observeValueForKeyPath:(NSString *)key ofObject:(TabView *)web change:(NSDictionary *)change context:(void *)context {
	if ([key isEqualToString:@"title"]) {
		podTitleChange(web.tab, chars(web.title));
	} else if (sameOrigin(web.URL, web.pageURL)) {
		web.pageURL = web.URL;
		[self showPageURL:web];
	}
}

- (void)webView:(TabView *)web
	decidePolicyForNavigationAction:(WKNavigationAction *)action
	                    preferences:(WKWebpagePreferences *)preferences
	                decisionHandler:(void (^)(WKNavigationActionPolicy, WKWebpagePreferences *))decide {
	NSURL *url = action.request.URL;
	BOOL commandClick = (action.modifierFlags & NSEventModifierFlagCommand) != 0;
	BOOL middleClick = action.buttonNumber > 1;
	BOOL wantsNewTab = action.navigationType == WKNavigationTypeLinkActivated && (commandClick || middleClick);
	if (wantsNewTab && [self takeNewTabClick]) {
		decide(WKNavigationActionPolicyCancel, preferences);
		[self openInBackground:action from:web];
		return;
	}
	if (podRequiresHTTPS(chars(url.absoluteString))) {
		if (@available(macOS 15.2, *)) {
			preferences.preferredHTTPSNavigationPolicy = WKWebpagePreferencesUpgradeToHTTPSPolicyErrorOnFailure;
		} else if (action.targetFrame.mainFrame && [url.scheme isEqualToString:@"http"]) {
			decide(WKNavigationActionPolicyCancel, preferences);
			[self showError:@"This address uses http. Reload to try it over https." at:url in:web suggestHTTP:YES];
			return;
		}
	}
	decide(WKNavigationActionPolicyAllow, preferences);
}

- (void)openInBackground:(WKNavigationAction *)action from:(TabView *)web {
	BOOL sendsReferrer = [action.request valueForHTTPHeaderField:@"Referer"] != nil;
	self.openingInBackground = YES;
	[web callAsyncJavaScript:@"window.open(url, '_blank', privacy)"
	               arguments:@{
		               @"url" : action.request.URL.absoluteString,
		               @"privacy" : sendsReferrer ? @"noopener" : @"noreferrer"
	               }
	                 inFrame:action.sourceFrame
	          inContentWorld:WKContentWorld.defaultClientWorld
	       completionHandler:^(id result, NSError *error) { self.openingInBackground = NO; }];
}

- (void)webView:(TabView *)web
	decidePolicyForNavigationResponse:(WKNavigationResponse *)response
	                  decisionHandler:(void (^)(WKNavigationResponsePolicy))decide {
	NSURL *url = response.response.URL;
	if (response.forMainFrame && [url.scheme isEqualToString:@"http"] && podRequiresHTTPS(chars(url.absoluteString))) {
		decide(WKNavigationResponsePolicyCancel);
		[self showError:@"This page only came over http, so Dolphin did not open it." at:url in:web suggestHTTP:YES];
		return;
	}
	decide(response.canShowMIMEType ? WKNavigationResponsePolicyAllow : WKNavigationResponsePolicyCancel);
}

- (void)webView:(TabView *)web didCommitNavigation:(WKNavigation *)navigation {
	web.showingError = NO;
	web.pageURL = web.URL;
	[self showPageURL:web];
}

- (void)webView:(TabView *)web didFailProvisionalNavigation:(WKNavigation *)navigation withError:(NSError *)error {
	NSURL *url = error.userInfo[NSURLErrorFailingURLErrorKey];
	BOOL network = [error.domain isEqualToString:NSURLErrorDomain];
	NSArray *silent = network
		? @[ @(NSURLErrorCancelled), @(NSURLErrorUnsupportedURL) ]
		: @[ @(webKitCannotShowURL), @(webKitPolicyCancelled), @(webKitMediaTookOver) ];
	if (!url || web.showingError || [silent containsObject:@(error.code)]) {
		[self showPageURL:web];
		return;
	}
	BOOL noHTTPS = network
		? error.code == NSURLErrorSecureConnectionFailed || error.code == NSURLErrorCannotConnectToHost
		: error.code != webKitContentBlocked;
	[self showError:error.localizedDescription at:url in:web suggestHTTP:noHTTPS];
}

- (void)showError:(NSString *)reason at:(NSURL *)url in:(TabView *)web suggestHTTP:(BOOL)suggestHTTP {
	if (podRequiresHTTPS(chars(url.absoluteString))) {
		if (suggestHTTP) {
			reason = [reason stringByAppendingFormat:
				@"\n\nIf this site has no https, add this line to your config and restart Dolphin:\nallow_http %@", url.host];
		}
		NSURLComponents *secure = [NSURLComponents componentsWithURL:url resolvingAgainstBaseURL:NO];
		secure.scheme = @"https";
		url = secure.URL ?: url;
	}
	NSString *body = CFBridgingRelease(CFXMLCreateStringByEscapingEntities(NULL, (__bridge CFStringRef)reason, NULL));
	NSString *page = [NSString stringWithFormat:
		@"<meta name=color-scheme content='light dark'><title>Can't open page</title>"
		@"<body style='font:16px system-ui;margin:4em;white-space:pre-line'>%@", body];
	web.showingError = YES;
	[web loadSimulatedRequest:[NSURLRequest requestWithURL:url] responseHTMLString:page];
}

- (WKWebView *)webView:(WKWebView *)web
	createWebViewWithConfiguration:(WKWebViewConfiguration *)config
	           forNavigationAction:(WKNavigationAction *)action
	                windowFeatures:(WKWindowFeatures *)features {
	TabView *opened = [self addTabWithConfiguration:config];
	if (self.openingInBackground) {
		podTabEvent("opened_in_background", opened.tab);
	} else {
		podTabEvent("opened", opened.tab);
		[self focusPage];
	}
	return opened;
}

- (void)webViewDidClose:(TabView *)web {
	int tab = web.tab;
	dispatch_async(dispatch_get_main_queue(), ^{ podTabEvent("closed", tab); });
}

- (NSString *)nameOf:(WKFrameInfo *)frame {
	return frame.securityOrigin.host.length ? frame.securityOrigin.host : @"Unknown page";
}

- (NSAlert *)alert:(NSString *)message from:(WKFrameInfo *)frame {
	NSAlert *alert = [NSAlert new];
	alert.messageText = [self nameOf:frame];
	alert.informativeText = message;
	[alert addButtonWithTitle:@"OK"];
	return alert;
}

- (void)webView:(WKWebView *)web
	runJavaScriptAlertPanelWithMessage:(NSString *)message
	                  initiatedByFrame:(WKFrameInfo *)frame
	                 completionHandler:(void (^)(void))done {
	if (web != self.web) {
		done();
		return;
	}
	[[self alert:message from:frame] beginSheetModalForWindow:self.window
	                                        completionHandler:^(NSModalResponse response) { done(); }];
}

- (void)webView:(WKWebView *)web
	runJavaScriptConfirmPanelWithMessage:(NSString *)message
	                    initiatedByFrame:(WKFrameInfo *)frame
	                   completionHandler:(void (^)(BOOL))done {
	if (web != self.web) {
		done(NO);
		return;
	}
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
	if (web != self.web) {
		done(nil);
		return;
	}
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
	if (web != self.web) {
		done(nil);
		return;
	}
	NSOpenPanel *panel = [NSOpenPanel openPanel];
	panel.message = [NSString stringWithFormat:@"Choose a file for %@", [self nameOf:frame]];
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
	[pod watchNewTabClicks];
}

void podSetKeys(const char *script) {
	WKUserContentController *content = pod.config.userContentController;
	WKContentWorld *world = WKContentWorld.defaultClientWorld;
	[content addUserScript:[[WKUserScript alloc] initWithSource:text(script)
	                                              injectionTime:WKUserScriptInjectionTimeAtDocumentStart
	                                           forMainFrameOnly:NO
	                                             inContentWorld:world]];
	[content addScriptMessageHandler:pod contentWorld:world name:@"dolphin"];
}

void podSetFilters(const char *dir, const char *filterID, const char *domains, const char *allowed) {
	pod.filterStore = [WKContentRuleListStore storeWithURL:[NSURL fileURLWithPath:text(dir) isDirectory:YES]];
	pod.filterID = text(filterID);
	pod.blockedDomains = lines(domains);
	pod.adSites = lines(allowed);
}

void podApplyFilters(void) {
	[pod applyFilters:^(BOOL ok) { podTabEvent(ok ? "filters_ready" : "filters_failed", 0); }];
}

void podWake(void) {
	dispatch_async(dispatch_get_main_queue(), ^{ podTabEvent("wake", 0); });
}

void podRun(void) {
	[NSApp run];
}

int podNewTab(void) {
	return [pod addTabWithConfiguration:pod.config].tab;
}

void podSwitchTab(int tab) {
	[pod switchTab:tab];
}

void podCloseTab(int tab) {
	[pod closeTab:tab];
}

void podUpdateTabs(const char *titles, int active) {
	[pod updateTabs:[text(titles) componentsSeparatedByString:@"\n"] active:active];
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

void podFind(const char *words) {
	[pod find:text(words)];
}

void podFocusURLBar(const char *start) {
	[pod focusURLBar:text(start)];
}

void podSetURLBar(const char *s) {
	if (!pod.typing) {
		pod.urlBar.stringValue = text(s);
	}
}

void podSetTitle(const char *s) {
	pod.window.title = text(s);
}
