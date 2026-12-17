// Standalone WebKit renderer. Only an offline, non-activating benchmark panel.
#import <Cocoa/Cocoa.h>
#import <WebKit/WebKit.h>

// Exercise WebKit frame callbacks offscreen without bringing a window forward.
// This samples scheduling and layout, not physical display presentation.
@interface ProbePanel : NSPanel
@end
@implementation ProbePanel
- (NSWindowOcclusionState)occlusionState { return NSWindowOcclusionStateVisible; }
@end
static double started;
@interface Sink : NSObject <WKScriptMessageHandler>
@end
@implementation Sink
- (void)userContentController:(WKUserContentController *)controller didReceiveScriptMessage:(WKScriptMessage *)message {
    if ([message.body isEqual:@"ready"]) {
        started = (NSProcessInfo.processInfo.systemUptime - started) * 1000;
        return;
    }
    if (![message.body isKindOfClass:NSDictionary.class]) exit(2);
    NSMutableDictionary *result = [message.body mutableCopy];
    result[@"panelReadyMs"] = @(started);
    NSData *json = [NSJSONSerialization dataWithJSONObject:result options:0 error:nil];
    fwrite(json.bytes, 1, json.length, stdout);
    puts("");
    exit(result[@"error"] ? 1 : 0);
}
@end

int main(int argc, const char **argv) {
  @autoreleasepool {
    if (argc != 2 || !getenv("OGMA_OFFLINE")) return 1;
    NSURL *url = [NSURL URLWithString:@(argv[1])];
    if (![url.host isEqual:@"127.0.0.1"] || ![url.scheme isEqual:@"http"]) return 1;
    started = NSProcessInfo.processInfo.systemUptime;
    [NSApplication sharedApplication];
    [NSApp setActivationPolicy:NSApplicationActivationPolicyProhibited];
    WKWebViewConfiguration *cfg = [WKWebViewConfiguration new];
    cfg.websiteDataStore = WKWebsiteDataStore.nonPersistentDataStore;
    [cfg.userContentController addUserScript:[[WKUserScript alloc] initWithSource:@"window.onerror=m=>window.err=m" injectionTime:WKUserScriptInjectionTimeAtDocumentStart forMainFrameOnly:YES]];
    [cfg.userContentController addScriptMessageHandler:[Sink new] name:@"sample"];
    if (@available(macOS 14.0, *)) cfg.preferences.inactiveSchedulingPolicy = WKInactiveSchedulingPolicyNone;
    NSPanel *panel = [[ProbePanel alloc] initWithContentRect:NSMakeRect(-30000, -30000, 1160, 760)
      styleMask:NSWindowStyleMaskBorderless|NSWindowStyleMaskNonactivatingPanel backing:NSBackingStoreBuffered defer:NO];
    panel.hidesOnDeactivate = NO;
    panel.ignoresMouseEvents = YES;
    WKWebView *web = [[WKWebView alloc] initWithFrame:panel.contentView.bounds configuration:cfg];
    panel.contentView = web;
    [panel orderBack:nil];
    [web loadRequest:[NSURLRequest requestWithURL:url]];
    dispatch_after(dispatch_time(DISPATCH_TIME_NOW, 3*NSEC_PER_SEC),dispatch_get_main_queue(),^{
       [web evaluateJavaScript:@"[document.visibilityState,document.body.innerText.slice(0,90),document.querySelector('.scroll')?.scrollHeight,window.err,window.phase]" completionHandler:^(id value,NSError *error){NSLog(@"probe %@ %@",value,error);}];
    });
    dispatch_after(dispatch_time(DISPATCH_TIME_NOW, 40*NSEC_PER_SEC),dispatch_get_main_queue(),^{exit(3);});
    [NSApp run];
  }
  return 1;
}
