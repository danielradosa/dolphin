#import <Carbon/Carbon.h>
#import <Cocoa/Cocoa.h>
#import <WebKit/WebKit.h>
#include "_cgo_export.h"

static const CGFloat normalFontSize = 12;
static CGFloat fontSize = normalFontSize;
static NSString *fontName;
static NSString *themeName;
static unsigned shades[5][2];
static NSArray<NSArray<NSString *> *> *shortcuts;

static CGFloat scaled(CGFloat length) {
	return round(length * fontSize / normalFontSize);
}

#define lineHeight scaled(26)
#define modeWidth scaled(64)
#define sideWidth scaled(76)
#define zoomButtonWidth scaled(24)
#define zoomPercentWidth scaled(42)
#define zoomWidth (2 * zoomButtonWidth + zoomPercentWidth + 4)
#define tabStripHeight scaled(28)
#define maxTabWidth scaled(220)
#define closeWidth scaled(24)
#define plusWidth scaled(30)

static const CGFloat edgeGap = 10;
static const CGFloat addressInset = 4;
static const CGFloat labelPadding = 2;
static const NSTimeInterval newTabClickLifetime = 2;
static const CGFloat signInWidth = 240;

enum {
	webKitCannotShowURL = 101,
	webKitPolicyCancelled = 102,
	webKitContentBlocked = 104,
	webKitMediaTookOver = 204,
	webKitRedirectsToHTTP = 304,
	webKitOnlyHTTP = 305,
	firstErrorStatus = 400,
};

enum { barShade, pageShade, inkShade, quietShade, errorShade };

enum { heldCommand = 1, heldControl = 2, heldOption = 4, heldShift = 8, ownShortcut = 16 };

@interface TabView : WKWebView
@property int tab;
@property(strong) NSURL *pageURL;
@property BOOL showingError;
@property int status;
@end

@implementation TabView {
	NSHashTable<NSEvent *> *_keysInPage;
}

- (instancetype)initWithFrame:(NSRect)frame configuration:(WKWebViewConfiguration *)config {
	self = [super initWithFrame:frame configuration:config];
	_keysInPage = [NSHashTable
		hashTableWithOptions:NSPointerFunctionsWeakMemory | NSPointerFunctionsObjectPointerPersonality];
	return self;
}

- (BOOL)performKeyEquivalent:(NSEvent *)event {
	BOOL wentToPage = [super performKeyEquivalent:event];
	if (wentToPage) {
		[_keysInPage addObject:event];
	}
	return wentToPage;
}

- (void)keyDown:(NSEvent *)event {
	if ([_keysInPage containsObject:event]) {
		[_keysInPage removeObject:event];
		return;
	}
	[_keysInPage addObject:event];
	[super keyDown:event];
}

@end

static NSColor *shade(int part) {
	unsigned light = shades[part][0], dark = shades[part][1];
	return [NSColor colorWithName:nil dynamicProvider:^NSColor *(NSAppearance *appearance) {
		NSAppearanceName match = [appearance
			bestMatchFromAppearancesWithNames:@[ NSAppearanceNameAqua, NSAppearanceNameDarkAqua ]];
		unsigned hex = [match isEqualToString:NSAppearanceNameDarkAqua] ? dark : light;
		return [NSColor colorWithSRGBRed:((hex >> 16) & 0xFF) / 255.0
		                           green:((hex >> 8) & 0xFF) / 255.0
		                            blue:(hex & 0xFF) / 255.0
		                           alpha:1];
	}];
}

static NSColor *barColor(void) {
	return shade(barShade);
}

static NSColor *pageColor(void) {
	return shade(pageShade);
}

static NSColor *inkColor(void) {
	return shade(inkShade);
}

static NSColor *quietColor(void) {
	return shade(quietShade);
}

static NSColor *errorColor(void) {
	return shade(errorShade);
}

static NSFont *fontOf(CGFloat size, NSFontWeight weight) {
	CGFloat points = size * fontSize / normalFontSize;
	if (fontName.length > 0 && [NSFontManager.sharedFontManager.availableFontFamilies containsObject:fontName]) {
		NSInteger step = weight > NSFontWeightRegular ? 6 : 5;
		NSFont *font = [NSFontManager.sharedFontManager fontWithFamily:fontName traits:0 weight:step size:points];
		if (font) {
			return font;
		}
	}
	return [NSFont systemFontOfSize:points weight:weight];
}

@interface FillView : NSView
@property(nonatomic, strong) NSColor *fill;
@end

@implementation FillView

- (void)setFill:(NSColor *)fill {
	_fill = fill;
	self.needsDisplay = YES;
}

- (void)drawRect:(NSRect)dirty {
	[self.fill setFill];
	NSRectFill(self.bounds);
}

@end

@interface TabItem : FillView
@property int tab;
@property(strong) NSButton *title;
@property(strong) NSButton *close;
@end

@implementation TabItem
@end

@interface SuggestionRow : FillView
@property(copy) NSArray<NSString *> *parts;
@property(strong) NSTextField *words;
@property(copy) NSString *address;
@property(copy) void (^onPick)(NSString *address);
@end

@implementation SuggestionRow

- (void)mouseDown:(NSEvent *)event {
	self.onPick(self.address);
}

- (BOOL)isAccessibilityElement {
	return YES;
}

- (NSAccessibilityRole)accessibilityRole {
	return NSAccessibilityButtonRole;
}

- (BOOL)accessibilityPerformPress {
	self.onPick(self.address);
	return YES;
}

@end

@interface AddressField : NSTextField
@property(copy) void (^onFocus)(void);
@property(copy) void (^onBlur)(void);
@end

@implementation AddressField

- (BOOL)becomeFirstResponder {
	BOOL accepted = [super becomeFirstResponder];
	if (accepted && self.onFocus) {
		self.onFocus();
	}
	return accepted;
}

- (void)textDidEndEditing:(NSNotification *)note {
	[super textDidEndEditing:note];
	if (self.onBlur) {
		self.onBlur();
	}
}

- (void)mouseDown:(NSEvent *)event {
	[self selectText:nil];
}

@end

@interface MacPod : NSObject <NSApplicationDelegate, NSWindowDelegate, NSTextFieldDelegate, WKNavigationDelegate,
                             WKUIDelegate, WKScriptMessageHandler, WKURLSchemeHandler, WKDownloadDelegate>
@property(strong) NSWindow *window;
@property(strong) FillView *backdrop;
@property(strong) FillView *line;
@property(strong) FillView *addressBox;
@property(strong) AddressField *urlBar;
@property(strong) NSMutableArray<SuggestionRow *> *suggestions;
@property int picked;
@property(strong) NSTextField *message;
@property(strong) NSTextField *modeLabel;
@property(strong) NSTextField *sideLabel;
@property(strong) NSButton *zoomPercent;
@property(strong) FillView *tabStrip;
@property(strong) NSMutableArray<TabItem *> *tabItems;
@property(strong) NSButton *plus;
@property(copy) NSString *mode;
@property BOOL editing;
@property(strong) WKWebViewConfiguration *config;
@property(strong) NSMutableDictionary<NSNumber *, TabView *> *tabs;
@property(strong) TabView *web;
@property int lastTab;
@property int lastUnnamedDownload;
@property BOOL openingInBackground;
@property NSTimeInterval newTabClick;
@property(copy) NSString *cookies;
@property BOOL saveHistory;
@property(strong) WKContentRuleListStore *filterStore;
@property(copy) NSString *filterID;
@property(copy) void (^filtersDone)(BOOL ok);
@property(strong) NSMutableDictionary<NSNumber *, WKDownload *> *downloads;
@property(strong) NSMutableArray<NSURL *> *waitingURLs;
@property BOOL ready;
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

static int tabNumberOf(NSEvent *event) {
	NSEventModifierFlags modifiers = NSEventModifierFlagCommand | NSEventModifierFlagShift |
		NSEventModifierFlagControl | NSEventModifierFlagOption;
	if (event.type != NSEventTypeKeyDown || (event.modifierFlags & modifiers) != NSEventModifierFlagCommand) {
		return 0;
	}
	switch (event.keyCode) {
		case kVK_ANSI_1:
		case kVK_ANSI_Keypad1:
			return 1;
		case kVK_ANSI_2:
		case kVK_ANSI_Keypad2:
			return 2;
		case kVK_ANSI_3:
		case kVK_ANSI_Keypad3:
			return 3;
		case kVK_ANSI_4:
		case kVK_ANSI_Keypad4:
			return 4;
		case kVK_ANSI_5:
		case kVK_ANSI_Keypad5:
			return 5;
		case kVK_ANSI_6:
		case kVK_ANSI_Keypad6:
			return 6;
		case kVK_ANSI_7:
		case kVK_ANSI_Keypad7:
			return 7;
		case kVK_ANSI_8:
		case kVK_ANSI_Keypad8:
			return 8;
		case kVK_ANSI_9:
		case kVK_ANSI_Keypad9:
			return 9;
		default:
			return 0;
	}
}

static NSString *menuKey(NSString *name) {
	static NSDictionary<NSString *, NSNumber *> *named;
	if (!named) {
		named = @{
			@"tab" : @(NSTabCharacter), @"enter" : @(NSCarriageReturnCharacter), @"space" : @(' '),
			@"plus" : @('+'), @"minus" : @('-'),
			@"left" : @(NSLeftArrowFunctionKey), @"right" : @(NSRightArrowFunctionKey),
			@"up" : @(NSUpArrowFunctionKey), @"down" : @(NSDownArrowFunctionKey),
			@"home" : @(NSHomeFunctionKey), @"end" : @(NSEndFunctionKey),
			@"pageup" : @(NSPageUpFunctionKey), @"pagedown" : @(NSPageDownFunctionKey),
		};
	}
	unichar key = named[name].unsignedShortValue;
	if (!key && name.length > 1 && [name hasPrefix:@"f"]) {
		key = (unichar)(NSF1FunctionKey + [name substringFromIndex:1].intValue - 1);
	}
	return key ? [NSString stringWithCharacters:&key length:1] : name;
}

static NSEventModifierFlags menuModifiers(int held) {
	return (held & heldCommand ? NSEventModifierFlagCommand : 0) | (held & heldControl ? NSEventModifierFlagControl : 0) |
		(held & heldOption ? NSEventModifierFlagOption : 0) | (held & heldShift ? NSEventModifierFlagShift : 0);
}

static BOOL isFnControl(NSEvent *event, unsigned short key) {
	NSEventModifierFlags modifiers = NSEventModifierFlagCommand | NSEventModifierFlagShift |
		NSEventModifierFlagControl | NSEventModifierFlagOption | NSEventModifierFlagFunction;
	return event.type == NSEventTypeKeyDown && event.keyCode == key &&
		(event.modifierFlags & modifiers) == (NSEventModifierFlagFunction | NSEventModifierFlagControl);
}

static char *problemKind(NSError *error) {
	if ([error.domain isEqualToString:NSURLErrorDomain]) {
		switch (error.code) {
			case NSURLErrorNotConnectedToInternet:
				return "offline";
			case NSURLErrorCannotFindHost:
			case NSURLErrorDNSLookupFailed:
				return "no_site";
			case NSURLErrorCannotConnectToHost:
				return "no_answer";
			case NSURLErrorTimedOut:
				return "timeout";
			case NSURLErrorNetworkConnectionLost:
				return "lost";
			case NSURLErrorHTTPTooManyRedirects:
				return "redirects";
			case NSURLErrorFileDoesNotExist:
				return "no_file";
			case NSURLErrorSecureConnectionFailed:
			case NSURLErrorServerCertificateHasBadDate:
			case NSURLErrorServerCertificateUntrusted:
			case NSURLErrorServerCertificateHasUnknownRoot:
			case NSURLErrorServerCertificateNotYetValid:
				return "unsafe";
			default:
				return "other";
		}
	}
	switch (error.code) {
		case webKitContentBlocked:
			return "blocked";
		case webKitRedirectsToHTTP:
		case webKitOnlyHTTP:
			return "http_only";
		default:
			return "other";
	}
}

static BOOL isAttachment(NSURLResponse *response) {
	if (![response isKindOfClass:NSHTTPURLResponse.class]) {
		return NO;
	}
	NSString *use = [(NSHTTPURLResponse *)response valueForHTTPHeaderField:@"Content-Disposition"];
	return [use.lowercaseString hasPrefix:@"attachment"];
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
	[self add:@"Settings" action:@"settings" to:app];
	[app addItem:NSMenuItem.separatorItem];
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
	[self add:@"New Tab" action:@"new_tab" to:tabs];
	[self add:@"Close Tab" action:@"close_tab" to:tabs];
	[self add:@"Reopen Closed Tab" action:@"reopen_tab" to:tabs];
	[tabs addItem:NSMenuItem.separatorItem];
	[self add:@"Next Tab" action:@"next_tab" to:tabs];
	[self add:@"Previous Tab" action:@"previous_tab" to:tabs];

	NSMenu *page = [[NSMenu alloc] initWithTitle:@"Page"];
	[self add:@"Address Bar" action:@"focus_url" to:page];
	[self add:@"Reload" action:@"reload" to:page];
	[self add:@"Back" action:@"back" to:page];
	[self add:@"Forward" action:@"forward" to:page];
	[self add:@"Find" action:@"find" to:page];
	[self add:@"Find Next" action:@"find_next" to:page];
	[page addItem:NSMenuItem.separatorItem];
	[self add:@"Zoom In" action:@"zoom_in" to:page];
	[self add:@"Zoom Out" action:@"zoom_out" to:page];
	[self add:@"Actual Size" action:@"zoom_reset" to:page];
	[page addItem:NSMenuItem.separatorItem];
	[self add:@"History" action:@"history" to:page];
	[self add:@"Downloads" action:@"downloads" to:page];

	NSMenu *window = [[NSMenu alloc] initWithTitle:@"Window"];
	[window addItemWithTitle:@"Minimize" action:@selector(performMiniaturize:) keyEquivalent:@"m"];
	[window addItemWithTitle:@"Zoom" action:@selector(performZoom:) keyEquivalent:@""];

	NSMenu *bar = [NSMenu new];
	for (NSMenu *menu in @[ app, edit, page, tabs, window ]) {
		[bar addItemWithTitle:menu.title action:nil keyEquivalent:@""].submenu = menu;
	}
	NSApp.mainMenu = bar;
	NSApp.windowsMenu = window;
}

- (BOOL)moveWindowFor:(NSEvent *)event {
	BOOL fills = isFnControl(event, kVK_ANSI_F), centers = isFnControl(event, kVK_ANSI_C);
	BOOL movable = self.window.isKeyWindow && !(self.window.styleMask & NSWindowStyleMaskFullScreen);
	if (!(fills || centers) || !movable) {
		return NO;
	}
	if ([NSApp.mainMenu performKeyEquivalent:event]) {
		return YES;
	}
	NSRect screen = self.window.screen.visibleFrame, frame = self.window.frame;
	if (fills) {
		frame = screen;
	} else {
		frame.origin.x = round(NSMidX(screen) - frame.size.width / 2);
		frame.origin.y = round(NSMidY(screen) - frame.size.height / 2);
	}
	[self.window setFrame:frame display:YES animate:YES];
	return YES;
}

- (void)add:(NSString *)title action:(NSString *)name to:(NSMenu *)menu {
	NSMenuItem *shown = [self itemNamed:title action:name in:menu];
	for (NSArray<NSString *> *shortcut in shortcuts) {
		if (![shortcut[2] isEqualToString:name]) {
			continue;
		}
		NSMenuItem *item = shown;
		if (shown.keyEquivalent.length > 0) {
			item = [self itemNamed:title action:name in:menu];
			item.hidden = YES;
			item.allowsKeyEquivalentWhenHidden = YES;
		}
		if (@available(macOS 12.0, *)) {
			item.allowsAutomaticKeyEquivalentLocalization = !(shortcut[0].intValue & ownShortcut);
		}
		item.keyEquivalent = menuKey(shortcut[1]);
		item.keyEquivalentModifierMask = menuModifiers(shortcut[0].intValue);
	}
}

- (NSMenuItem *)itemNamed:(NSString *)title action:(NSString *)name in:(NSMenu *)menu {
	NSMenuItem *item = [menu addItemWithTitle:title action:@selector(runAction:) keyEquivalent:@""];
	item.representedObject = name;
	item.target = self;
	return item;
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
	if (![message.body isKindOfClass:NSString.class]) {
		return;
	}
	if ([message.body hasPrefix:@"mode_"]) {
		podTabEvent(chars(message.body), ((TabView *)message.webView).tab);
	} else if (message.webView == self.web) {
		[self runActionNamed:message.body];
	}
}

- (void)watchInput {
	[NSEvent addLocalMonitorForEventsMatchingMask:NSEventMaskKeyDown | NSEventMaskLeftMouseDown
	                                      handler:^NSEvent *(NSEvent *event) {
		[self clearMessage];
		if ([self moveWindowFor:event]) {
			return nil;
		}
		int number = tabNumberOf(event);
		if (number > 0 && ![NSApp.mainMenu performKeyEquivalent:event]) {
			[self runActionNamed:[NSString stringWithFormat:@"tab_%d", number]];
		}
		return number > 0 ? nil : event;
	}];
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
	self.window.titlebarAppearsTransparent = YES;
	self.window.titlebarSeparatorStyle = NSTitlebarSeparatorStyleNone;
	self.window.backgroundColor = barColor();
	self.window.delegate = self;
	[self.window center];

	self.backdrop = [[FillView alloc] initWithFrame:self.window.contentView.bounds];
	self.backdrop.fill = pageColor();
	self.backdrop.autoresizingMask = NSViewWidthSizable | NSViewHeightSizable;
	[self.window.contentView addSubview:self.backdrop];
	[self buildLine];
	[self buildTabStrip];

	self.config = [self webConfiguration];
	[self.config.userContentController addScriptMessageHandler:self
	                                              contentWorld:WKContentWorld.defaultClientWorld
	                                                      name:@"dolphin"];
	self.tabs = [NSMutableDictionary new];
	self.downloads = [NSMutableDictionary new];
	self.waitingURLs = [NSMutableArray new];
	self.window.initialFirstResponder = self.urlBar;
}

- (void)useTheme {
	NSAppearanceName name = [themeName isEqualToString:@"dark"] ? NSAppearanceNameDarkAqua : NSAppearanceNameAqua;
	NSApp.appearance = [themeName isEqualToString:@"system"] ? nil : [NSAppearance appearanceNamed:name];
}

- (void)restyle {
	BOOL wasEditing = self.editing;
	[self useTheme];
	self.window.backgroundColor = barColor();
	self.backdrop.fill = pageColor();
	[self.line removeFromSuperview];
	[self.tabStrip removeFromSuperview];
	[self buildLine];
	[self buildTabStrip];
	[self showSuggestions:@[]];
	for (TabView *web in self.tabs.allValues) {
		web.frame = [self pageFrame];
	}
	self.window.initialFirstResponder = self.urlBar;
	if (wasEditing) {
		[self focusPage];
	}
}

- (void)useCookies:(NSString *)cookies {
	self.cookies = cookies;
	if (![cookies isEqualToString:@"persistent"]) {
		wipeSavedCookies();
	}
	WKUserContentController *content = self.config.userContentController;
	self.config = [self webConfiguration];
	self.config.userContentController = content;
	[self applyCookiePolicy:^{
		for (TabView *web in self.tabs.allValues) {
			[self replace:web];
		}
	}];
}

- (void)replace:(TabView *)old {
	BOOL shown = old == self.web, focused = [self.window.firstResponder isKindOfClass:NSView.class] &&
		[(NSView *)self.window.firstResponder isDescendantOf:old];
	id state = old.pageURL ? old.interactionState : nil;
	TabView *web = [self viewForTab:old.tab configuration:self.config];
	web.pageZoom = old.pageZoom;
	web.hidden = !shown;
	if (shown) {
		self.web = web;
	}
	if (focused) {
		[self focusPage];
	}
	[self retire:old];
	if (state) {
		web.interactionState = state;
	}
}

- (NSTextField *)labelWithFont:(NSFont *)font color:(NSColor *)color frame:(NSRect)frame {
	NSTextField *label = [NSTextField labelWithString:@""];
	label.font = font;
	label.textColor = color;
	label.lineBreakMode = NSLineBreakByTruncatingTail;
	label.frame = frame;
	return label;
}

- (void)buildLine {
	NSView *content = self.window.contentView;
	CGFloat width = content.bounds.size.width;
	FillView *line = [[FillView alloc] initWithFrame:NSMakeRect(0, 0, width, lineHeight)];
	line.fill = barColor();
	line.autoresizingMask = NSViewWidthSizable | NSViewMaxYMargin;
	[content addSubview:line];
	self.line = line;

	self.mode = @"";
	self.modeLabel = [self labelWithFont:fontOf(12, NSFontWeightMedium)
	                               color:inkColor()
	                               frame:NSMakeRect(edgeGap - 2, scaled(4), modeWidth - edgeGap, scaled(16))];
	[line addSubview:self.modeLabel];

	self.sideLabel = [self labelWithFont:fontOf(12, NSFontWeightRegular)
	                               color:quietColor()
	                               frame:NSMakeRect(width - zoomWidth - sideWidth, scaled(4), sideWidth - edgeGap + 2, scaled(16))];
	self.sideLabel.alignment = NSTextAlignmentRight;
	self.sideLabel.autoresizingMask = NSViewMinXMargin;
	[line addSubview:self.sideLabel];
	[self buildZoomIn:line];

	NSRect box = NSMakeRect(0, 0, width - sideWidth - zoomWidth, lineHeight);
	self.addressBox = [[FillView alloc] initWithFrame:box];
	self.addressBox.fill = barColor();
	self.addressBox.autoresizingMask = NSViewWidthSizable;
	[line addSubview:self.addressBox];

	NSRect inner = NSMakeRect(0, scaled(4), box.size.width, scaled(17));
	self.message = [self labelWithFont:fontOf(13, NSFontWeightRegular) color:inkColor() frame:inner];
	self.message.autoresizingMask = NSViewWidthSizable;
	self.message.hidden = YES;
	[self.addressBox addSubview:self.message];

	self.urlBar = [[AddressField alloc] initWithFrame:inner];
	self.urlBar.autoresizingMask = NSViewWidthSizable;
	self.urlBar.bezeled = NO;
	self.urlBar.bordered = NO;
	self.urlBar.drawsBackground = NO;
	self.urlBar.focusRingType = NSFocusRingTypeNone;
	self.urlBar.font = fontOf(13, NSFontWeightRegular);
	self.urlBar.textColor = inkColor();
	self.urlBar.automaticTextCompletionEnabled = NO;
	self.urlBar.cell.usesSingleLineMode = NO;
	self.urlBar.cell.wraps = NO;
	self.urlBar.cell.scrollable = YES;
	self.urlBar.cell.lineBreakMode = NSLineBreakByTruncatingTail;
	self.urlBar.cell.sendsActionOnEndEditing = NO;
	self.urlBar.accessibilityLabel = @"Address";
	self.urlBar.delegate = self;
	self.urlBar.target = self;
	self.urlBar.action = @selector(submit);
	self.urlBar.onFocus = ^{
		pod.editing = YES;
		pod.message.stringValue = @"";
		[pod updateLine];
	};
	self.urlBar.onBlur = ^{
		pod.editing = NO;
		[pod updateLine];
	};
	[self.addressBox addSubview:self.urlBar];
	[self layoutAddress];
}

- (void)buildZoomIn:(NSView *)line {
	NSButton *out = [self buttonWithSymbol:@"minus" named:@"Zoom out" action:@selector(zoomOut)];
	NSButton *in = [self buttonWithSymbol:@"plus" named:@"Zoom in" action:@selector(zoomIn)];
	self.zoomPercent = [NSButton buttonWithTitle:@"100%" target:self action:@selector(resetZoom)];
	self.zoomPercent.bordered = NO;
	self.zoomPercent.refusesFirstResponder = YES;
	self.zoomPercent.font = fontOf(12, NSFontWeightRegular);
	self.zoomPercent.contentTintColor = quietColor();
	self.zoomPercent.toolTip = @"Back to 100%";

	CGFloat left = line.bounds.size.width - zoomWidth;
	out.frame = NSMakeRect(left, scaled(3), zoomButtonWidth, scaled(20));
	self.zoomPercent.frame = NSMakeRect(left + zoomButtonWidth, scaled(3), zoomPercentWidth, scaled(20));
	in.frame = NSMakeRect(left + zoomButtonWidth + zoomPercentWidth, scaled(3), zoomButtonWidth, scaled(20));
	for (NSView *part in @[ out, self.zoomPercent, in ]) {
		part.autoresizingMask = NSViewMinXMargin;
		[line addSubview:part];
	}
}

- (void)zoomOut {
	[self runActionNamed:@"zoom_out"];
}

- (void)zoomIn {
	[self runActionNamed:@"zoom_in"];
}

- (void)resetZoom {
	[self runActionNamed:@"zoom_reset"];
}

- (void)layoutAddress {
	BOOL alone = self.mode.length == 0;
	CGFloat left = alone ? 0 : modeWidth, inset = alone ? edgeGap - labelPadding : addressInset;
	CGFloat width = self.addressBox.superview.bounds.size.width - left - sideWidth - zoomWidth;
	self.addressBox.frame = NSMakeRect(left, 0, width, lineHeight);
	CGFloat baseline = NSMaxY(self.sideLabel.frame) - self.sideLabel.firstBaselineOffsetFromTop;
	for (NSView *view in @[ self.message, self.urlBar ]) {
		NSRect frame = view.frame;
		frame.origin.x = inset;
		frame.origin.y = round(baseline + view.firstBaselineOffsetFromTop - frame.size.height);
		frame.size.width = width - 2 * inset;
		view.frame = frame;
	}
}

- (void)showSuggestions:(NSArray<NSString *> *)lines {
	for (SuggestionRow *row in self.suggestions) {
		[row removeFromSuperview];
	}
	self.suggestions = [NSMutableArray new];
	self.picked = -1;
	if (!self.editing) {
		return;
	}
	NSView *content = self.window.contentView;
	CGFloat left = NSMinX(self.addressBox.frame) + NSMinX(self.urlBar.frame), width = content.bounds.size.width;
	for (NSString *line in lines) {
		NSArray<NSString *> *parts = [line componentsSeparatedByString:@"\t"];
		CGFloat bottom = lineHeight * (self.suggestions.count + 1);
		SuggestionRow *row = [[SuggestionRow alloc] initWithFrame:NSMakeRect(0, bottom, width, lineHeight)];
		row.fill = barColor();
		row.autoresizingMask = NSViewWidthSizable;
		row.address = parts.lastObject;
		row.accessibilityLabel = [parts componentsJoinedByString:@", "];
		row.onPick = ^(NSString *address) { [pod submitText:address]; };

		NSTextField *words = [self labelWithFont:fontOf(13, NSFontWeightRegular)
		                                   color:inkColor()
		                                   frame:NSMakeRect(left, scaled(4), width - 2 * left, scaled(17))];
		words.attributedStringValue = [self wordsFor:parts picked:NO];
		row.parts = parts;
		row.words = words;
		words.autoresizingMask = NSViewWidthSizable;
		[row addSubview:words];
		[content addSubview:row];
		[self.suggestions addObject:row];
	}
}

- (NSAttributedString *)wordsFor:(NSArray<NSString *> *)parts picked:(BOOL)picked {
	NSMutableParagraphStyle *style = [NSMutableParagraphStyle new];
	style.lineBreakMode = NSLineBreakByTruncatingTail;
	NSDictionary *strong = @{
		NSFontAttributeName : fontOf(13, NSFontWeightRegular), NSForegroundColorAttributeName : inkColor(),
		NSParagraphStyleAttributeName : style
	};
	NSDictionary *quiet = @{
		NSFontAttributeName : fontOf(12, NSFontWeightRegular), NSForegroundColorAttributeName : picked ? inkColor() : quietColor(),
		NSParagraphStyleAttributeName : style
	};
	if (parts.firstObject.length == 0) {
		return [[NSAttributedString alloc] initWithString:parts.lastObject attributes:strong];
	}
	NSMutableAttributedString *words = [[NSMutableAttributedString alloc] initWithString:parts.firstObject attributes:strong];
	[words appendAttributedString:[[NSAttributedString alloc] initWithString:[@"   " stringByAppendingString:parts.lastObject]
	                                                              attributes:quiet]];
	return words;
}

- (BOOL)pick:(int)step {
	int count = (int)self.suggestions.count;
	if (count == 0) {
		return NO;
	}
	self.picked = (self.picked + 1 + step + count + 1) % (count + 1) - 1;
	for (int i = 0; i < count; i++) {
		SuggestionRow *row = self.suggestions[i];
		row.fill = i == self.picked ? pageColor() : barColor();
		row.words.attributedStringValue = [self wordsFor:row.parts picked:i == self.picked];
	}
	if (self.picked >= 0) {
		NSAccessibilityPostNotificationWithUserInfo(self.window, NSAccessibilityAnnouncementRequestedNotification,
			@{NSAccessibilityAnnouncementKey : self.suggestions[self.picked].accessibilityLabel});
	}
	return YES;
}

- (void)updateLine {
	if (!self.editing && self.suggestions.count > 0) {
		[self showSuggestions:@[]];
	}
	BOOL showsMessage = self.message.stringValue.length > 0 && !self.editing;
	self.message.hidden = !showsMessage;
	self.urlBar.hidden = showsMessage;
	self.addressBox.fill = self.editing ? pageColor() : barColor();
	self.modeLabel.stringValue = self.editing && self.mode.length > 0 ? @"Address" : self.mode;
}

- (void)showMessage:(NSString *)words isError:(BOOL)isError {
	self.message.stringValue = words;
	self.message.textColor = isError ? errorColor() : inkColor();
	[self updateLine];
}

- (void)clearMessage {
	if (self.message.stringValue.length > 0) {
		self.message.stringValue = @"";
		[self updateLine];
	}
}

- (NSButton *)buttonWithSymbol:(NSString *)symbol named:(NSString *)name action:(SEL)action {
	NSImage *image = [NSImage imageWithSystemSymbolName:symbol accessibilityDescription:name];
	NSButton *button = [NSButton buttonWithImage:image target:self action:action];
	button.symbolConfiguration = [NSImageSymbolConfiguration configurationWithPointSize:10 * fontSize / normalFontSize weight:NSFontWeightRegular];
	button.contentTintColor = quietColor();
	button.bordered = NO;
	button.refusesFirstResponder = YES;
	button.toolTip = name;
	return button;
}

- (void)buildTabStrip {
	NSView *content = self.window.contentView;
	NSSize size = content.bounds.size;
	self.tabStrip = [[FillView alloc]
		initWithFrame:NSMakeRect(0, size.height - tabStripHeight, size.width, tabStripHeight)];
	self.tabStrip.fill = barColor();
	self.tabStrip.autoresizingMask = NSViewWidthSizable | NSViewMinYMargin;
	self.tabStrip.hidden = YES;
	[content addSubview:self.tabStrip];

	self.tabItems = [NSMutableArray new];
	self.plus = [self buttonWithSymbol:@"plus" named:@"New tab" action:@selector(plusTab)];
	[self.tabStrip addSubview:self.plus];
}

- (void)addTabItem {
	TabItem *item = [TabItem new];
	item.title = [NSButton buttonWithTitle:@"" target:self action:@selector(pickTab:)];
	item.title.bordered = NO;
	item.title.refusesFirstResponder = YES;
	item.title.font = fontOf(12, NSFontWeightRegular);
	item.title.alignment = NSTextAlignmentLeft;
	item.title.cell.lineBreakMode = NSLineBreakByTruncatingTail;
	item.close = [self buttonWithSymbol:@"xmark" named:@"Close tab" action:@selector(closeTabItem:)];
	[item addSubview:item.title];
	[item addSubview:item.close];
	[self.tabStrip addSubview:item];
	[self.tabItems addObject:item];
}

- (void)layoutTabItems {
	if (self.tabItems.count == 0) {
		return;
	}
	CGFloat space = self.tabStrip.bounds.size.width - plusWidth;
	CGFloat width = floor(MIN(maxTabWidth, space / self.tabItems.count));
	CGFloat x = 0;
	for (TabItem *item in self.tabItems) {
		item.frame = NSMakeRect(x, 0, width, tabStripHeight);
		item.title.frame = NSMakeRect(8, scaled(4), MAX(0, width - closeWidth - 10), scaled(20));
		item.close.frame = NSMakeRect(width - closeWidth, scaled(4), scaled(20), scaled(20));
		x += width;
	}
	self.plus.frame = NSMakeRect(x + 5, scaled(4), scaled(20), scaled(20));
}

- (void)windowDidBecomeKey:(NSNotification *)note {
	if (self.ready) {
		podFocused();
	}
}

- (void)windowDidResize:(NSNotification *)note {
	[self layoutTabItems];
}

- (NSRect)pageFrame {
	NSRect frame = self.window.contentView.bounds;
	frame.origin.y = lineHeight;
	frame.size.height -= lineHeight + (self.tabStrip.hidden ? 0 : tabStripHeight);
	return frame;
}

- (TabView *)addTabWithConfiguration:(WKWebViewConfiguration *)config {
	return [self viewForTab:++self.lastTab configuration:config];
}

- (TabView *)viewForTab:(int)tab configuration:(WKWebViewConfiguration *)config {
	TabView *web = [[TabView alloc] initWithFrame:[self pageFrame] configuration:config];
	web.tab = tab;
	web.hidden = YES;
	web.autoresizingMask = NSViewWidthSizable | NSViewHeightSizable;
	web.allowsBackForwardNavigationGestures = YES;
	web.allowsMagnification = YES;
	web.navigationDelegate = self;
	web.UIDelegate = self;
	[web addObserver:self forKeyPath:@"URL" options:0 context:nil];
	[web addObserver:self forKeyPath:@"title" options:0 context:nil];
	[web addObserver:self forKeyPath:@"loading" options:0 context:nil];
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
	[self clearMessage];
	self.web = next;
	next.hidden = NO;
	BOOL blank = podIsBlank(chars(next.pageURL.absoluteString));
	[self.window makeFirstResponder:blank ? self.urlBar : next];
	previous.hidden = YES;
}

- (void)retire:(TabView *)web {
	[web removeObserver:self forKeyPath:@"URL"];
	[web removeObserver:self forKeyPath:@"title"];
	[web removeObserver:self forKeyPath:@"loading"];
	web.navigationDelegate = nil;
	web.UIDelegate = nil;
	[web stopLoading];
	[web removeFromSuperview];
}

- (void)closeTab:(int)tab {
	TabView *web = self.tabs[@(tab)];
	if (!web) {
		return;
	}
	[self retire:web];
	[self.tabs removeObjectForKey:@(tab)];
	if (self.tabs.count == 0) {
		self.ready = NO;
		self.web = nil;
		[self.window close];
	}
}

- (void)updateTabs:(NSArray<NSString *> *)labels active:(int)active {
	while (self.tabItems.count > labels.count) {
		[self.tabItems.lastObject removeFromSuperview];
		[self.tabItems removeLastObject];
	}
	while (self.tabItems.count < labels.count) {
		[self addTabItem];
	}
	for (NSUInteger i = 0; i < labels.count; i++) {
		TabItem *item = self.tabItems[i];
		BOOL isActive = i == (NSUInteger)active;
		NSString *title = [labels[i] substringFromIndex:NSMaxRange([labels[i] rangeOfString:@" "])];
		item.tab = labels[i].intValue;
		item.fill = isActive ? pageColor() : barColor();
		item.title.title = title;
		item.title.toolTip = title;
		item.title.contentTintColor = isActive ? inkColor() : quietColor();
	}
	[self layoutTabItems];

	BOOL hidden = labels.count < 2;
	if (self.tabStrip.hidden != hidden) {
		self.tabStrip.hidden = hidden;
		for (TabView *web in self.tabs.allValues) {
			web.frame = [self pageFrame];
		}
	}
}

- (void)pickTab:(NSButton *)button {
	[self sendTabEvent:"picked" for:button];
}

- (void)closeTabItem:(NSButton *)button {
	[self sendTabEvent:"closed" for:button];
}

- (void)sendTabEvent:(char *)event for:(NSButton *)button {
	int tab = ((TabItem *)button.superview).tab;
	if (!self.window.attachedSheet) {
		dispatch_async(dispatch_get_main_queue(), ^{ podTabEvent(event, tab); });
	}
}

- (void)plusTab {
	[self runActionNamed:@"new_tab"];
}

- (void)webView:(WKWebView *)web startURLSchemeTask:(id<WKURLSchemeTask>)task {
	char *html = podPage(chars(task.request.URL.absoluteString));
	NSData *page = [text(html) dataUsingEncoding:NSUTF8StringEncoding];
	free(html);
	if (page.length == 0) {
		[task didFailWithError:[NSError errorWithDomain:NSURLErrorDomain code:NSURLErrorFileDoesNotExist userInfo:nil]];
		return;
	}
	NSDictionary *headers = @{ @"Content-Type" : @"text/html; charset=utf-8", @"Cache-Control" : @"no-store" };
	[task didReceiveResponse:[[NSHTTPURLResponse alloc] initWithURL:task.request.URL
	                                                     statusCode:200
	                                                    HTTPVersion:@"HTTP/1.1"
	                                                   headerFields:headers]];
	[task didReceiveData:page];
	[task didFinish];
}

- (void)webView:(WKWebView *)web stopURLSchemeTask:(id<WKURLSchemeTask>)task {
}

- (WKWebViewConfiguration *)webConfiguration {
	WKWebViewConfiguration *config = [WKWebViewConfiguration new];
	[config setURLSchemeHandler:self forURLScheme:@"dolphin"];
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
			[self clearMessage];
			podReady();
			[self openWaitingURLs];
		}];
	}];
}

- (void)application:(NSApplication *)app openURLs:(NSArray<NSURL *> *)urls {
	[self.waitingURLs addObjectsFromArray:urls];
	[self openWaitingURLs];
}

- (void)windowDidEndSheet:(NSNotification *)note {
	dispatch_async(dispatch_get_main_queue(), ^{ [self openWaitingURLs]; });
}

- (void)openWaitingURLs {
	if (!self.ready || self.window.attachedSheet || self.waitingURLs.count == 0) {
		return;
	}
	NSArray<NSURL *> *urls = self.waitingURLs.copy;
	[self.waitingURLs removeAllObjects];
	for (NSURL *url in urls) {
		podOpenURL(chars(url.absoluteString));
	}
	if (self.window.miniaturized) {
		[self.window deminiaturize:nil];
	}
}

- (void)applyCookiePolicy:(void (^)(void))done {
	if (![self.cookies isEqualToString:@"none"]) {
		done();
		return;
	}
	if (@available(macOS 14.0, *)) {
		[self.config.websiteDataStore.httpCookieStore
			setCookiePolicy:WKCookiePolicyDisallow
			completionHandler:done];
		return;
	}
	done();
}

- (void)forgetPageCookies {
	if (@available(macOS 14.0, *)) {
		return;
	}
	if ([self.cookies isEqualToString:@"none"]) {
		[self.config.websiteDataStore removeDataOfTypes:[NSSet setWithObject:WKWebsiteDataTypeCookies]
		                                  modifiedSince:NSDate.distantPast
		                              completionHandler:^{}];
	}
}

- (void)applyFilters:(void (^)(BOOL ok))done {
	self.filtersDone = done;
	if (self.filterID.length == 0) {
		[self useFilters:@[] complete:YES];
		return;
	}
	[self.filterStore getAvailableContentRuleListIdentifiers:^(NSArray<NSString *> *names) {
		NSArray<NSString *> *saved = [names filteredArrayUsingPredicate:
			[NSPredicate predicateWithFormat:@"SELF BEGINSWITH %@", self.filterID]];
		int parts = [saved.firstObject componentsSeparatedByString:@"-"].lastObject.intValue;
		if (parts == 0 || saved.count != (NSUInteger)parts) {
			[self prepareFilters];
			return;
		}
		[self collectFilters:parts using:^(NSString *name, int part, void (^take)(WKContentRuleList *, NSError *)) {
			[self.filterStore lookUpContentRuleListForIdentifier:name completionHandler:take];
		} then:^(NSArray<WKContentRuleList *> *filters) {
			if (filters.count == saved.count) {
				[self useFilters:filters complete:YES];
			} else {
				[self prepareFilters];
			}
		}];
	}];
}

- (void)prepareFilters {
	if (!self.ready) {
		[self.window makeFirstResponder:nil];
	}
	[self showMessage:@"Preparing the ad blocker, this takes a few seconds" isError:NO];
	podPrepareRules();
}

- (void)compileFilters:(int)parts {
	[self collectFilters:parts using:^(NSString *name, int part, void (^take)(WKContentRuleList *, NSError *)) {
		char *rules = podRules(part);
		[self.filterStore compileContentRuleListForIdentifier:name
		                               encodedContentRuleList:text(rules)
		                                    completionHandler:take];
		free(rules);
	} then:^(NSArray<WKContentRuleList *> *filters) {
		[self useFilters:filters complete:filters.count == (NSUInteger)parts];
	}];
}

- (void)collectFilters:(int)parts
                 using:(void (^)(NSString *name, int part, void (^take)(WKContentRuleList *, NSError *)))find
                  then:(void (^)(NSArray<WKContentRuleList *> *))done {
	NSMutableArray<WKContentRuleList *> *filters = [NSMutableArray new];
	dispatch_group_t group = dispatch_group_create();
	for (int part = 0; part < parts; part++) {
		dispatch_group_enter(group);
		find([NSString stringWithFormat:@"%@-%d-%d", self.filterID, part, parts], part, ^(WKContentRuleList *filter, NSError *error) {
			if (filter) {
				[filters addObject:filter];
			} else {
				fprintf(stderr, "dolphin: ad blocker error: %s\n", error.localizedDescription.UTF8String);
			}
			dispatch_group_leave(group);
		});
	}
	dispatch_group_notify(group, dispatch_get_main_queue(), ^{ done(filters); });
}

- (void)useFilters:(NSArray<WKContentRuleList *> *)filters complete:(BOOL)complete {
	if (filters.count > 0 || complete) {
		WKUserContentController *content = self.config.userContentController;
		[content removeAllContentRuleLists];
		for (WKContentRuleList *filter in filters) {
			[content addContentRuleList:filter];
		}
		[self removeOldFilters];
	}
	void (^done)(BOOL) = self.filtersDone;
	self.filtersDone = nil;
	done(complete);
}

- (void)removeOldFilters {
	NSString *current = self.filterID;
	[self.filterStore getAvailableContentRuleListIdentifiers:^(NSArray<NSString *> *names) {
		for (NSString *name in names) {
			if (current.length == 0 || ![name hasPrefix:current]) {
				[self.filterStore removeContentRuleListForIdentifier:name completionHandler:^(NSError *error) {}];
			}
		}
	}];
}

- (BOOL)applicationShouldTerminateAfterLastWindowClosed:(NSApplication *)app {
	return YES;
}

- (void)applicationWillTerminate:(NSNotification *)note {
	BOOL fullScreen = (self.window.styleMask & NSWindowStyleMaskFullScreen) != 0;
	podQuit(chars(fullScreen ? @"" : self.window.stringWithSavedFrame));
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
	if (!podIsBlank(chars(address))) {
		[self focusPage];
	}
	return YES;
}

- (void)submit {
	BOOL hasPick = self.picked >= 0 && self.picked < (int)self.suggestions.count;
	[self submitText:hasPick ? self.suggestions[self.picked].address : self.urlBar.stringValue];
}

- (void)submitText:(NSString *)input {
	if (!self.ready) {
		return;
	}
	self.typing = NO;
	self.submitting = YES;
	podSubmitURL(chars(input));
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
				[self showMessage:[NSString stringWithFormat:@"Not found: %@", words] isError:YES];
			}
		}];
}

- (void)focusURLBar:(NSString *)start {
	[self clearMessage];
	[self.window makeFirstResponder:self.urlBar];
	if (start.length > 0) {
		self.urlBar.currentEditor.string = start;
		self.urlBar.currentEditor.selectedRange = NSMakeRange(start.length, 0);
		self.typing = YES;
	}
}

- (BOOL)control:(NSControl *)control textView:(NSTextView *)editor doCommandBySelector:(SEL)command {
	if (command == @selector(moveUp:) || command == @selector(insertTab:)) {
		return [self pick:1];
	}
	if (command == @selector(moveDown:) || command == @selector(insertBacktab:)) {
		return [self pick:-1];
	}
	if (command != @selector(cancelOperation:)) {
		return NO;
	}
	[self focusPage];
	return YES;
}

- (void)controlTextDidChange:(NSNotification *)note {
	self.typing = YES;
	NSText *editor = self.urlBar.currentEditor;
	NSArray<NSString *> *lines = [editor.string componentsSeparatedByCharactersInSet:NSCharacterSet.newlineCharacterSet];
	if (lines.count > 1) {
		editor.string = [lines componentsJoinedByString:@" "];
	}
	podTyping(chars(editor.string));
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
	} else if ([key isEqualToString:@"loading"]) {
		podTabEvent(web.loading ? "loading" : "loaded", web.tab);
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
	if (podTakeCommand(chars(url.absoluteString))) {
		decide(WKNavigationActionPolicyCancel, preferences);
		return;
	}
	if (action.shouldPerformDownload) {
		BOOL allowed = [self mayDownload:url];
		decide(allowed ? WKNavigationActionPolicyDownload : WKNavigationActionPolicyCancel, preferences);
		return;
	}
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
			[self showProblem:"http_only" detail:nil at:url in:web needsHTTP:YES];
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
		[self showProblem:"http_only" detail:nil at:url in:web needsHTTP:YES];
		return;
	}
	if (response.forMainFrame) {
		BOOL http = [response.response isKindOfClass:NSHTTPURLResponse.class];
		web.status = http ? (int)((NSHTTPURLResponse *)response.response).statusCode : 0;
		if (web.status >= firstErrorStatus && !response.canShowMIMEType) {
			decide(WKNavigationResponsePolicyCancel);
			[self showProblem:"status" detail:nil at:url in:web needsHTTP:NO];
			return;
		}
	}
	if (response.canShowMIMEType && !isAttachment(response.response)) {
		decide(WKNavigationResponsePolicyAllow);
		return;
	}
	decide([self mayDownload:url] ? WKNavigationResponsePolicyDownload : WKNavigationResponsePolicyCancel);
}

- (BOOL)mayDownload:(NSURL *)url {
	if ([url.scheme isEqualToString:@"http"] && podRequiresHTTPS(chars(url.absoluteString))) {
		[self showMessage:@"Not downloaded, because the site only offers this file over http" isError:YES];
		return NO;
	}
	return YES;
}

- (void)webView:(TabView *)web navigationAction:(WKNavigationAction *)action didBecomeDownload:(WKDownload *)download {
	[self take:download from:web];
}

- (void)webView:(TabView *)web navigationResponse:(WKNavigationResponse *)response didBecomeDownload:(WKDownload *)download {
	[self take:download from:web];
}

- (void)take:(WKDownload *)download from:(TabView *)web {
	download.delegate = self;
	self.downloads[@(--self.lastUnnamedDownload)] = download;
	if (!web.pageURL && self.tabs.count > 1) {
		int tab = web.tab;
		dispatch_async(dispatch_get_main_queue(), ^{ podTabEvent("closed", tab); });
	}
}

- (NSNumber *)numberOf:(WKDownload *)download {
	return [self.downloads allKeysForObject:download].firstObject;
}

- (void)download:(WKDownload *)download
	decideDestinationUsingResponse:(NSURLResponse *)response
	             suggestedFilename:(NSString *)name
	             completionHandler:(void (^)(NSURL *))done {
	NSString *folder = [NSSearchPathForDirectoriesInDomains(NSDownloadsDirectory, NSUserDomainMask, YES) firstObject];
	NSURL *url = download.originalRequest.URL ?: response.URL;
	char *path;
	int number = podStartDownload(chars(url.absoluteString), chars(name), chars(folder), &path);
	NSNumber *unnamed = [self numberOf:download];
	if (unnamed) {
		[self.downloads removeObjectForKey:unnamed];
	}
	self.downloads[@(number)] = download;
	done([NSURL fileURLWithPath:text(path)]);
	free(path);
}

- (void)download:(WKDownload *)download
	willPerformHTTPRedirection:(NSHTTPURLResponse *)response
	                newRequest:(NSURLRequest *)request
	           decisionHandler:(void (^)(WKDownloadRedirectPolicy))decide {
	decide([self mayDownload:request.URL] ? WKDownloadRedirectPolicyAllow : WKDownloadRedirectPolicyCancel);
}

- (void)downloadDidFinish:(WKDownload *)download {
	[self end:download problem:@""];
}

- (void)download:(WKDownload *)download didFailWithError:(NSError *)error resumeData:(NSData *)data {
	[self end:download problem:error.localizedDescription ?: @"The connection was lost."];
}

- (void)end:(WKDownload *)download problem:(NSString *)problem {
	NSNumber *number = [self numberOf:download];
	if (!number) {
		return;
	}
	[self.downloads removeObjectForKey:number];
	if (number.intValue > 0) {
		podDownloadEnded(number.intValue, download.progress.completedUnitCount, chars(problem));
	} else if (problem.length > 0) {
		[self showMessage:[@"Could not download the file. " stringByAppendingString:problem] isError:YES];
	}
}

- (void)webView:(TabView *)web didStartProvisionalNavigation:(WKNavigation *)navigation {
	web.status = 0;
}

- (void)webView:(TabView *)web didCommitNavigation:(WKNavigation *)navigation {
	web.showingError = NO;
	web.pageURL = web.URL;
	podTabEvent("mode_keys", web.tab);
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
		: error.code == webKitRedirectsToHTTP || error.code == webKitOnlyHTTP;
	[self showProblem:problemKind(error) detail:error.localizedDescription at:url in:web needsHTTP:noHTTPS];
}

- (void)webView:(TabView *)web
	didReceiveAuthenticationChallenge:(NSURLAuthenticationChallenge *)challenge
	                completionHandler:(void (^)(NSURLSessionAuthChallengeDisposition, NSURLCredential *))answer {
	NSURLProtectionSpace *place = challenge.protectionSpace;
	NSArray *withPassword = @[
		NSURLAuthenticationMethodHTTPBasic, NSURLAuthenticationMethodHTTPDigest, NSURLAuthenticationMethodNTLM
	];
	BOOL isPage = place.isProxy || [place.host caseInsensitiveCompare:web.URL.host ?: @""] == NSOrderedSame;
	if (![withPassword containsObject:place.authenticationMethod] || !isPage || web != self.web || self.window.attachedSheet) {
		answer(NSURLSessionAuthChallengePerformDefaultHandling, nil);
		return;
	}
	[self askToSignIn:challenge then:^(NSURLCredential *credential) {
		answer(NSURLSessionAuthChallengeUseCredential, credential);
	}];
}

- (void)askToSignIn:(NSURLAuthenticationChallenge *)challenge then:(void (^)(NSURLCredential *))done {
	NSURLProtectionSpace *place = challenge.protectionSpace;
	NSMutableArray<NSString *> *words = [NSMutableArray new];
	[words addObject:challenge.previousFailureCount > 0
		? @"This name or password was not accepted. Try again."
		: @"Sign in with your name and password to open this page."];
	if (!place.receivesCredentialSecurely) {
		[words addObject:@"The connection is not encrypted, so others on the network could read the password."];
	}

	NSTextField *name = [[NSTextField alloc] initWithFrame:NSMakeRect(0, 32, signInWidth, 24)];
	NSSecureTextField *password = [[NSSecureTextField alloc] initWithFrame:NSMakeRect(0, 0, signInWidth, 24)];
	name.placeholderString = name.accessibilityLabel = @"Name";
	password.placeholderString = password.accessibilityLabel = @"Password";
	name.contentType = NSTextContentTypeUsername;
	password.contentType = NSTextContentTypePassword;
	name.stringValue = challenge.proposedCredential.user ?: @"";
	name.nextKeyView = password;
	password.nextKeyView = name;
	NSView *fields = [[NSView alloc] initWithFrame:NSMakeRect(0, 0, signInWidth, 56)];
	[fields addSubview:name];
	[fields addSubview:password];

	NSAlert *alert = [NSAlert new];
	alert.messageText = place.isProxy ? [@"Proxy " stringByAppendingString:place.host] : place.host;
	alert.informativeText = [words componentsJoinedByString:@" "];
	alert.accessoryView = fields;
	[alert addButtonWithTitle:@"Sign In"];
	[alert addButtonWithTitle:@"Cancel"];
	alert.window.initialFirstResponder = name.stringValue.length > 0 ? password : name;
	[alert beginSheetModalForWindow:self.window
	              completionHandler:^(NSModalResponse response) {
		              done(response == NSAlertFirstButtonReturn
			              ? [NSURLCredential credentialWithUser:name.stringValue
			                                           password:password.stringValue
			                                        persistence:NSURLCredentialPersistenceForSession]
			              : nil);
	              }];
}

- (void)webView:(TabView *)web didFinishNavigation:(WKNavigation *)navigation {
	[self forgetPageCookies];
	if (web.status < firstErrorStatus) {
		return;
	}
	NSURL *url = web.URL;
	[web evaluateJavaScript:
			@"!document.scripts.length && !document.body?.textContent.trim() && "
			 "[...document.body?.children ?? []].every(el => el.localName === 'pre')"
	                inFrame:nil
	         inContentWorld:WKContentWorld.defaultClientWorld
	      completionHandler:^(id isEmpty, NSError *error) {
		      if ([isEmpty isEqual:@YES] && !web.loading && [web.URL isEqual:url]) {
			      [self showProblem:"status" detail:nil at:url in:web needsHTTP:NO];
		      }
	      }];
}

- (void)webViewWebContentProcessDidTerminate:(TabView *)web {
	if (web.pageURL) {
		[self showProblem:"crashed" detail:nil at:web.pageURL in:web needsHTTP:NO];
	}
}

- (void)showProblem:(char *)kind
             detail:(NSString *)detail
                 at:(NSURL *)url
                 in:(TabView *)web
          needsHTTP:(BOOL)needsHTTP {
	BOOL requiresHTTPS = podRequiresHTTPS(chars(url.absoluteString));
	if (requiresHTTPS) {
		NSURLComponents *secure = [NSURLComponents componentsWithURL:url resolvingAgainstBaseURL:NO];
		secure.scheme = @"https";
		url = secure.URL ?: url;
	}
	char *html = podProblemPage(kind, chars(url.absoluteString), chars(detail), web.status, needsHTTP && requiresHTTPS);
	NSString *page = text(html);
	free(html);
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

- (void)_webViewDidRequestPointerLock:(WKWebView *)web completionHandler:(void (^)(BOOL allowed))done {
	BOOL allowed = web == self.web && self.window.isKeyWindow;
	done(allowed);
	if (allowed) {
		[self showMessage:@"Press Esc to get the mouse back" isError:NO];
	}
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
	NSTextField *input = [[NSTextField alloc] initWithFrame:NSMakeRect(0, 0, 240, 24)];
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

void podSetLook(const char *theme, const char *font, int size, const char *colors) {
	themeName = text(theme);
	fontName = text(font);
	fontSize = size;
	NSArray<NSString *> *parts = [text(colors) componentsSeparatedByString:@" "];
	for (NSUInteger i = 0; i < parts.count; i++) {
		[[NSScanner scannerWithString:parts[i]] scanHexInt:&shades[i / 2][i % 2]];
	}
}

void podSetShortcuts(const char *lines) {
	NSMutableArray *all = [NSMutableArray new];
	for (NSString *line in [text(lines) componentsSeparatedByString:@"\n"]) {
		NSArray *parts = [line componentsSeparatedByString:@" "];
		if (parts.count == 3) {
			[all addObject:parts];
		}
	}
	shortcuts = all;
}

void podCreate(const char *dataDir, const char *cookies, bool saveHistory, const char *windowState) {
	[NSApplication sharedApplication];
	NSApp.activationPolicy = NSApplicationActivationPolicyRegular;
	pod = [MacPod new];
	pod.cookies = text(cookies);
	pod.saveHistory = saveHistory;
	NSApp.delegate = pod;
	[pod useTheme];
	if (!saveHistory) {
		wipeVisitedSites();
	}
	if (![pod.cookies isEqualToString:@"persistent"]) {
		wipeSavedCookies();
	}
	[pod buildMenu];
	[pod buildWindow];
	if (*windowState) {
		[pod.window setFrameFromString:text(windowState)];
	}
	[pod watchInput];
}

static void addScript(const char *script, WKContentWorld *world) {
	if (!*script) {
		return;
	}
	[pod.config.userContentController
		addUserScript:[[WKUserScript alloc] initWithSource:text(script)
		                                     injectionTime:WKUserScriptInjectionTimeAtDocumentStart
		                                  forMainFrameOnly:NO
		                                    inContentWorld:world]];
}

void podSetScripts(const char *keys, const char *page) {
	[pod.config.userContentController removeAllUserScripts];
	addScript(keys, WKContentWorld.defaultClientWorld);
	addScript(page, WKContentWorld.pageWorld);
}

void podRunInPages(const char *script, const char *start) {
	for (TabView *web in pod.tabs.allValues) {
		if (web.URL && (!*start || [web.URL.absoluteString hasPrefix:text(start)])) {
			[web evaluateJavaScript:text(script)
			                inFrame:nil
			         inContentWorld:WKContentWorld.defaultClientWorld
			      completionHandler:nil];
		}
	}
}

void podRestyle(void) {
	[pod restyle];
}

void podUseShortcuts(void) {
	[pod buildMenu];
}

void podSetCookies(const char *cookies) {
	[pod useCookies:text(cookies)];
}

void podSetSaveHistory(bool saveHistory) {
	pod.saveHistory = saveHistory;
}

void podSetFilters(const char *dir, const char *filterID) {
	pod.filterStore = [WKContentRuleListStore storeWithURL:[NSURL fileURLWithPath:text(dir) isDirectory:YES]];
	pod.filterID = text(filterID);
}

void podApplyFilters(void) {
	[pod applyFilters:^(BOOL ok) { podTabEvent(ok ? "filters_ready" : "filters_failed", 0); }];
}

void podCompileFilters(int parts) {
	[pod compileFilters:parts];
}

void podDownloadSize(int number, int64_t *received, int64_t *total) {
	NSProgress *progress = pod.downloads[@(number)].progress;
	*received = progress.completedUnitCount;
	*total = progress.totalUnitCount;
}

void podStopDownload(int number) {
	WKDownload *download = pod.downloads[@(number)];
	[pod.downloads removeObjectForKey:@(number)];
	[download cancel:nil];
}

void podOpenFile(const char *path) {
	[NSWorkspace.sharedWorkspace openURL:[NSURL fileURLWithPath:text(path)]];
}

void podShowFile(const char *path) {
	[NSWorkspace.sharedWorkspace activateFileViewerSelectingURLs:@[ [NSURL fileURLWithPath:text(path)] ]];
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

void podUpdateTabs(const char *labels, int active) {
	[pod updateTabs:[text(labels) componentsSeparatedByString:@"\n"] active:active];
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

void podSetZoom(int tab, int percent) {
	pod.tabs[@(tab)].pageZoom = percent / 100.0;
}

void podSetStatus(const char *mode, const char *side, int zoom) {
	BOOL wasAlone = pod.mode.length == 0;
	pod.mode = text(mode);
	if (wasAlone != (pod.mode.length == 0)) {
		[pod layoutAddress];
	}
	pod.sideLabel.stringValue = text(side);
	pod.zoomPercent.title = [NSString stringWithFormat:@"%d%%", zoom];
	[pod updateLine];
}

void podShowMessage(const char *words, bool isError) {
	[pod showMessage:text(words) isError:isError];
}

void podSetURLBar(const char *s) {
	NSString *address = text(s);
	if (!pod.typing && ![address isEqualToString:pod.urlBar.stringValue]) {
		[pod clearMessage];
		pod.urlBar.stringValue = address;
	}
}

void podShowSuggestions(const char *lines) {
	[pod showSuggestions:*lines ? [text(lines) componentsSeparatedByString:@"\n"] : @[]];
}

void podSetTitle(const char *s) {
	pod.window.title = text(s);
}
