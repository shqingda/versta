// Compiled only for the opt-in local desktop test. Never post global input.
#import <Cocoa/Cocoa.h>
#import <Carbon/Carbon.h>
#import <WebKit/WebKit.h>
#import <dlfcn.h>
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
    // Preview pages may reorder sibling views. Keep pointing at the app
    // after the assistant has opened and hidden another browser page.
    static __weak WKWebView *appView;
    if (!appView || appView.window != w) appView = webView(w.contentView);
    WKWebView *web = appView;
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
    if ([action isEqual:@"look-dark"] || [action isEqual:@"look-light"]) {
        NSApp.appearance = [NSAppearance appearanceNamed:[action isEqual:@"look-dark"] ? NSAppearanceNameDarkAqua : NSAppearanceNameAqua];
        return 1;
    }
    // An event of no meaning: AppKit frees what the main thread has put aside.
    if ([action isEqual:@"event"]) {
        [NSApp postEvent:[NSEvent otherEventWithType:NSEventTypeApplicationDefined location:NSZeroPoint modifierFlags:0 timestamp:0 windowNumber:0 context:nil subtype:0 data1:0 data2:0] atStart:NO];
        return 1;
    }
    // The browser's page is the last web view, over the window's own.
    WKWebView *page = nil;
    for (NSView *v in web.superview.subviews)
        if (v != web && !v.hidden && [v isKindOfClass:WKWebView.class]) page = (WKWebView *)v;
    char name[200];
    int which, kind;
    double px, py;
    // "snap 0 FILE" keeps a picture of the window's page, "snap 1 FILE" of the browser's.
    if (sscanf(command, "snap %d %199s", &which, name) == 2) {
        WKWebView *v = which ? page : web;
        NSString *dir = @(getenv("VERSTA_TEST_SHOTS") ?: ""), *file = @(name);
        if (!v || !dir.length) return 0;
        [v takeSnapshotWithConfiguration:nil completionHandler:^(NSImage *image, NSError *error) {
            NSBitmapImageRep *bits = [NSBitmapImageRep imageRepWithData:image.TIFFRepresentation];
            [[bits representationUsingType:NSBitmapImageFileTypePNG properties:@{}] writeToFile:[dir stringByAppendingPathComponent:file] atomically:YES];
        }];
        return 1;
    }
    // "page TYPE X Y" gives the browser's page a mouse event, "page-key CODE" a key.
    if (sscanf(command, "page %d %lf %lf", &kind, &px, &py) == 3) {
        if (!page) return 0;
        NSPoint at = [page convertPoint:NSMakePoint(px, page.isFlipped ? py : page.bounds.size.height - py) toView:nil];
        NSEvent *e = [NSEvent mouseEventWithType:kind location:at modifierFlags:0 timestamp:NSProcessInfo.processInfo.systemUptime
            windowNumber:w.windowNumber context:nil eventNumber:1 clickCount:1 pressure:kind == NSEventTypeLeftMouseUp ? 0 : 1];
        if (kind == NSEventTypeLeftMouseDown) [page mouseDown:e];
        else if (kind == NSEventTypeLeftMouseUp) [page mouseUp:e];
        else if (kind == NSEventTypeLeftMouseDragged) [page mouseDragged:e];
        else [page mouseMoved:e];
        return 1;
    }
    // "snap-window FILE" keeps the window as it is on the screen, one page over the other.
    if (sscanf(command, "snap-window %199s", name) == 1) {
        NSString *dir = @(getenv("VERSTA_TEST_SHOTS") ?: ""), *file = @(name);
        CGImageRef (*shoot)(CGRect, uint32_t, uint32_t, uint32_t) = dlsym(RTLD_DEFAULT, "CGWindowListCreateImage");
        CGImageRef image = dir.length && shoot ? shoot(CGRectNull, kCGWindowListOptionIncludingWindow, (uint32_t)w.windowNumber, kCGWindowImageBoundsIgnoreFraming) : NULL;
        if (!image) return 0;
        NSBitmapImageRep *bits = [[NSBitmapImageRep alloc] initWithCGImage:image];
        CGImageRelease(image);
        return [[bits representationUsingType:NSBitmapImageFileTypePNG properties:@{}] writeToFile:[dir stringByAppendingPathComponent:file] atomically:YES];
    }
    // "page-at X Y" tells whether a press there, in the window's page, is the browser's page's.
    if (sscanf(command, "page-at %lf %lf", &px, &py) == 2) {
        NSPoint at = [web convertPoint:NSMakePoint(px, web.isFlipped ? py : web.bounds.size.height - py) toView:web.superview.superview];
        NSView *hit = [web.superview hitTest:at];
        return page && hit && [hit isDescendantOf:page];
    }
    if ([action isEqual:@"page?"]) return page != nil;
    if ([action isEqual:@"files?"]) return [w.attachedSheet isKindOfClass:NSOpenPanel.class];
    if ([action isEqual:@"files-cancel"]) { [(NSOpenPanel *)w.attachedSheet cancel:nil]; return true; }
    if ([action hasPrefix:@"page-title "]) return page && [page.title isEqual:[action substringFromIndex:11]];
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
