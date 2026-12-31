// scripts/verify-s6.sh <output-dir> webkit
// Exercise the installed macOS rendering engine without launching Versta.
#import <Cocoa/Cocoa.h>
#import <WebKit/WebKit.h>

@interface Suite : NSObject <WKNavigationDelegate>
@property NSWindow *window;
@property NSArray *cases;
@property NSString *script;
@property NSUInteger index;
@property int failures;
@end

@implementation Suite
- (void)runNext {
    if (self.index == self.cases.count) exit(self.failures ? 1 : 0);
    NSURL *url = [NSURL URLWithString:self.cases[self.index][@"url"]];
    if (![url.host isEqual:@"127.0.0.1"] || ![url.scheme isEqual:@"http"]) exit(2);

    WKWebViewConfiguration *config = [WKWebViewConfiguration new];
    config.websiteDataStore = WKWebsiteDataStore.nonPersistentDataStore;
    if (@available(macOS 14.0, *)) config.preferences.inactiveSchedulingPolicy = WKInactiveSchedulingPolicyNone;
    WKWebView *view = [[WKWebView alloc] initWithFrame:NSMakeRect(0, 0, 1160, 760) configuration:config];
    view.navigationDelegate = self;
    self.window.contentView = view;
    [view loadRequest:[NSURLRequest requestWithURL:url]];
    NSUInteger current = self.index;
    dispatch_after(dispatch_time(DISPATCH_TIME_NOW, 45 * NSEC_PER_SEC), dispatch_get_main_queue(), ^{
        if (current == self.index) {
            NSLog(@"Timeout: %@", self.cases[current][@"name"]);
            exit(1);
        }
    });
}

- (void)webView:(WKWebView *)view didFinishNavigation:(WKNavigation *)navigation {
    NSDictionary *test = self.cases[self.index];
    view.navigationDelegate = nil;
    [view callAsyncJavaScript:self.script arguments:test inFrame:nil inContentWorld:WKContentWorld.pageWorld
        completionHandler:^(id result, NSError *error) {
            BOOL ok = !error && [result isEqual:@YES];
            if (!ok) self.failures++;
            NSLog(@"%@ %@ %@ %@", test[@"language"], test[@"name"], ok ? @"PASS" : @"FAIL", error.userInfo ?: @"");
            self.index++;
            [self runNext];
        }];
}
@end

int main(void) {
    @autoreleasepool {
        NSData *input = NSFileHandle.fileHandleWithStandardInput.readDataToEndOfFile;
        NSDictionary *spec = [NSJSONSerialization JSONObjectWithData:input options:0 error:nil];
        if (![spec[@"cases"] count] || ![spec[@"script"] length]) return 2;
        [NSApplication sharedApplication];
        [NSApp setActivationPolicy:NSApplicationActivationPolicyProhibited];
        Suite *suite = [Suite new];
        suite.cases = spec[@"cases"];
        suite.script = spec[@"script"];
        suite.window = [[NSWindow alloc] initWithContentRect:NSMakeRect(0, 0, 1160, 760)
            styleMask:NSWindowStyleMaskBorderless backing:NSBackingStoreBuffered defer:NO];
        dispatch_async(dispatch_get_main_queue(), ^{ [suite runNext]; });
        [NSApp run];
    }
    return 1;
}
