// Compiled only for the opt-in local desktop test. Never post global input.
#import <Cocoa/Cocoa.h>
#import <Carbon/Carbon.h>
#import <WebKit/WebKit.h>
#import <objc/runtime.h>

static WKWebView *webView(NSView *root) {
    if ([root isKindOfClass:WKWebView.class]) return (WKWebView *)root;
    for (NSView *child in root.subviews) {
        WKWebView *found = webView(child);
        if (found) return found;
    }
    return nil;
}

// VERSTA_TEST_DARK runs this process alone as if the system were dark: what
// follows the system gets the dark appearance, and the setting stays as it is.
__attribute__((constructor)) static void darkSystem(void) {
    if (!getenv("VERSTA_TEST_DARK")) return;
    Method set = class_getInstanceMethod(NSApplication.class, @selector(setAppearance:));
    void (*original)(id, SEL, NSAppearance *) = (void *)method_getImplementation(set);
    method_setImplementation(set, imp_implementationWithBlock(^(id app, NSAppearance *look) {
        original(app, @selector(setAppearance:), look ?: [NSAppearance appearanceNamed:NSAppearanceNameDarkAqua]);
    }));
    [NSApplication.sharedApplication setAppearance:nil];
}

int nativeTest(void *handle, const char *command) {
    NSWindow *w = (__bridge NSWindow *)handle;
    WKWebView *web = webView(w.contentView);
    NSString *action = @(command);
    static TISInputSourceRef previous;
    static id observer;
    if (!observer) observer = [NSNotificationCenter.defaultCenter addObserverForName:nil object:w queue:nil usingBlock:^(NSNotification *n) {
        if ([n.name containsString:@"FullScreen"])
            fprintf(stderr, "VERSTA_TEST METRIC %s key=%d active=%d\n", n.name.UTF8String, w.isKeyWindow, NSApp.isActive);
    }];
    if ([action isEqual:@"window state"]) {
        fprintf(stderr, "VERSTA_TEST METRIC window mask=%lx visible=%d key=%d active=%d space=%d occluded=%d\n", (unsigned long)w.styleMask,
            w.isVisible, w.isKeyWindow, NSApp.isActive, w.isOnActiveSpace, !(w.occlusionState & NSWindowOcclusionStateVisible));
        return 1;
    }
    if ([action isEqual:@"activate"]) {
        [NSApp activateIgnoringOtherApps:YES];
        [w makeKeyAndOrderFront:nil];
        return web != nil;
    }
    if ([action isEqual:@"uncap"]) {
        // WebKit holds pages near 60 fps unless this feature is off. Test only.
        SEL list = NSSelectorFromString(@"_features"), set = NSSelectorFromString(@"_setEnabled:forFeature:");
        if (!web || ![WKPreferences respondsToSelector:list] || ![WKPreferences instancesRespondToSelector:set]) return 0;
        NSArray *features = ((id (*)(id, SEL))[WKPreferences methodForSelector:list])(WKPreferences.class, list);
        for (id feature in features) {
            if (![[feature valueForKey:@"key"] isEqual:@"PreferPageRenderingUpdatesNear60FPSEnabled"]) continue;
            WKPreferences *prefs = web.configuration.preferences;
            ((void (*)(id, SEL, BOOL, id))[prefs methodForSelector:set])(prefs, set, NO, feature);
            return 1;
        }
        return 0;
    }
    static TISInputSourceRef pinyin;
    if ([action isEqual:@"restore"]) {
        if (previous) TISSelectInputSource(previous);
        return 1;
    }
    if ([action isEqual:@"reselect"]) return pinyin && TISSelectInputSource(pinyin) == noErr;
    if ([action isEqual:@"restored"] || [action isEqual:@"selected"]) {
        TISInputSourceRef target = [action isEqual:@"restored"] ? previous : pinyin;
        if (!target) return 0;
        TISInputSourceRef current = TISCopyCurrentKeyboardInputSource();
        bool same = CFEqual(TISGetInputSourceProperty(target, kTISPropertyInputSourceID),
                            TISGetInputSourceProperty(current, kTISPropertyInputSourceID));
        CFRelease(current);
        return same;
    }
    if (!web || !w.isKeyWindow || !NSApp.isActive) {
        if (![action isEqual:@"active"]) fprintf(stderr, "VERSTA_TEST METRIC focus %d %d %d\n", web!=nil,w.isKeyWindow,NSApp.isActive);
        return 0;
    }
    if ([action isEqual:@"active"]) return 1;
    if ([action isEqual:@"pinyin"]) {
        previous = TISCopyCurrentKeyboardInputSource();
        NSString *original = (__bridge NSString *)TISGetInputSourceProperty(previous, kTISPropertyInputSourceID);

        if ([original hasSuffix:@".pinyin"] || [original isEqual:@"com.apple.inputmethod.SCIM.ITABC"]) {
            pinyin = previous;
            return 1;
        }
        for (id item in CFBridgingRelease(TISCreateInputSourceList(NULL, false))) {
            TISInputSourceRef ref = (__bridge TISInputSourceRef)item;
            NSString *name = (__bridge NSString *)TISGetInputSourceProperty(ref, kTISPropertyInputSourceID);
            if ([name hasSuffix:@".pinyin"] || [name isEqual:@"com.apple.inputmethod.SCIM.ITABC"]) {
                pinyin = (TISInputSourceRef)CFRetain(ref);
                return TISSelectInputSource(pinyin) == noErr;
            }
        }
        return 0;
    }
    double x, y;
    int type;
    if (sscanf(command, "mouse %d %lf %lf", &type, &x, &y) == 3) {
        NSPoint point = [web convertPoint:NSMakePoint(x, web.isFlipped ? y : web.bounds.size.height-y) toView:nil];
        NSEvent *e = [NSEvent mouseEventWithType:type location:point modifierFlags:0
            timestamp:NSProcessInfo.processInfo.systemUptime windowNumber:w.windowNumber
            context:nil eventNumber:1 clickCount:1 pressure:type == NSEventTypeLeftMouseUp ? 0 : 1];
        [w sendEvent:e];
        return 1;
    }
    if ([action isEqual:@"ascii"]) {
        TISInputSourceRef layout = TISCopyCurrentASCIICapableKeyboardLayoutInputSource();
        OSStatus status = TISSelectInputSource(layout);
        CFRelease(layout);
        return status == noErr;
    }
    if ([action isEqual:@"shift down"] || [action isEqual:@"shift up"]) {
        // A bare Shift tap switches a pinyin input method between Chinese and direct input.
        bool down = [action isEqual:@"shift down"];
        CGEventRef key = CGEventCreateKeyboardEvent(NULL, 56, down);
        CGEventSetType(key, kCGEventFlagsChanged);
        CGEventSetFlags(key, down ? kCGEventFlagMaskShift | 0x2 : 0);
        [w sendEvent:[NSEvent eventWithCGEvent:key]];
        CFRelease(key);
        return 1;
    }
    NSDictionary *keys = @{@"n":@45, @"i":@34, @"h":@4, @"a":@0, @"o":@31, @" ":@49, @"\r":@36};
    NSNumber *code = keys[action];
    if (!code) { fprintf(stderr, "VERSTA_TEST METRIC unknown key\n"); return 0; }
    // Deliver each key once, through the window. WebKit offers it to the input
    // method itself, offering it here as well would type or submit twice.
    for (int down = 1; down >= 0; down--) {
        CGEventRef key = CGEventCreateKeyboardEvent(NULL, code.intValue, down);
        CGEventSetFlags(key, 0);
        [w sendEvent:[NSEvent eventWithCGEvent:key]];
        CFRelease(key);
    }
    return 1;
}
