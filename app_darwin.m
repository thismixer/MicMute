#import <AppKit/AppKit.h>
#import <WebKit/WebKit.h>
#import <Carbon/Carbon.h>
#import <CoreAudio/CoreAudio.h>

static const AudioObjectPropertyAddress defaultInput = {
    kAudioHardwarePropertyDefaultInputDevice, kAudioObjectPropertyScopeGlobal, kAudioObjectPropertyElementMain};
static const AudioObjectPropertyAddress inputMute = {
    kAudioDevicePropertyMute, kAudioDevicePropertyScopeInput, kAudioObjectPropertyElementWildcard};
#import "_cgo_export.h"

static void sendMessage(NSDictionary *msg) {
    NSData *data = [NSJSONSerialization dataWithJSONObject:msg options:0 error:nil];
    NSString *json = [[NSString alloc] initWithData:data encoding:NSUTF8StringEncoding];
    mmEvent((char *)json.UTF8String);
}
static void action(NSString *name) { sendMessage(@{@"action":name}); }

static EventHotKeyRef keys[2];
static int registered[4] = {-2,0,-2,0};
static BOOL pressedKeys[2];
static BOOL installed = NO;

static void transition(int key, BOOL down) {
    if (key<0 || key>1 || pressedKeys[key]==down) return;
    pressedKeys[key]=down;
    if (key==0) action(down ? @"down" : @"up");
    else if (down) action(@"flip");
}

// Events sent straight to the focused window may bypass the system hotkey
// dispatcher. Only match the two registered shortcuts in this application.
static int modifiers(NSEvent *event) {
    NSUInteger flags=event.modifierFlags;
    int mods=0;
    if (flags & NSEventModifierFlagCommand) mods|=cmdKey;
    if (flags & NSEventModifierFlagOption) mods|=optionKey;
    if (flags & NSEventModifierFlagControl) mods|=controlKey;
    if (flags & NSEventModifierFlagShift) mods|=shiftKey;
    return mods;
}

static BOOL mouseShortcut(NSEvent *event) {
    NSInteger button=event.buttonNumber+1;
    if (button<3 || button>8) return NO;
    BOOL down=event.type==NSEventTypeOtherMouseDown;
    for (int i=0;i<2;++i) {
        if (registered[2*i]!=0x1000+button) continue;
        if (down ? modifiers(event)==registered[2*i+1] : pressedKeys[i]) {
            transition(i,down);
            return YES;
        }
    }
    return NO;
}

static NSEvent *localKey(NSEvent *event) {
    int mods=modifiers(event);
    for (int i=0;i<2;++i) {
        if (!keys[i]) continue;
        int required=registered[2*i+1];
        if (event.type==NSEventTypeFlagsChanged) {
            if ((mods & required)!=required) transition(i,NO);
            continue;
        }
        if (event.keyCode!=registered[2*i]) continue;
        if (event.type==NSEventTypeKeyDown && mods==required) {
            if (!event.isARepeat) transition(i,YES);
            return nil;
        }
        if (event.type==NSEventTypeKeyUp && pressedKeys[i]) {
            transition(i,NO);
            return nil;
        }
    }
    return event;
}

static OSStatus hotkey(EventHandlerCallRef handler, EventRef event, void *ctx) {
    EventHotKeyID ref;
    if (GetEventParameter(event,kEventParamDirectObject,typeEventHotKeyID,
            NULL,sizeof(ref),NULL,&ref)!=noErr || ref.signature!='MMut')
        return eventNotHandledErr;
    transition((int)ref.id-1,GetEventKind(event)==kEventHotKeyPressed);
    return noErr;
}

static void bindKeys(int hold, int hm, int toggle, int tm) {
    int requested[] = {hold,hm,toggle,tm};
    if (!memcmp(registered,requested,sizeof(requested))) return;
    memcpy(registered,requested,sizeof(requested));
    memset(pressedKeys,0,sizeof(pressedKeys));
    for (int i=0;i<2;++i) {
        if (keys[i]) UnregisterEventHotKey(keys[i]);
        keys[i]=NULL;
    }
    NSMutableArray *failed=[NSMutableArray array];
    for (int i=0;i<2;++i) {
        if (requested[i*2]<0 || requested[i*2]>=0x1000) continue;
        EventHotKeyID ref={'MMut',(UInt32)i+1};
        if (!installed || RegisterEventHotKey(requested[i*2],requested[i*2+1],ref,
                  GetApplicationEventTarget(),kEventHotKeyExclusive,&keys[i])!=noErr)
            [failed addObject:i==0 ? @"удержание" : @"переключение"];
    }
    NSString *warning=failed.count ? [NSString stringWithFormat:@"Не удалось назначить %@. Выберите другие клавиши.",
        [failed componentsJoinedByString:@" и "]] : @"";
    sendMessage(@{@"action":@"keyError",@"value":warning});
}

@interface MicApp : NSObject <NSApplicationDelegate,NSWindowDelegate,WKScriptMessageHandler,WKNavigationDelegate>
@property(nonatomic,strong) NSWindow *window;
@property(nonatomic,strong) WKWebView *web;
@property(nonatomic,strong) NSStatusItem *item;
@property(nonatomic,strong) NSMenu *statusMenu;
@property(nonatomic,strong) NSMenuItem *status;
@property(nonatomic,strong) NSMenuItem *toggle;
@property(nonatomic,copy) NSString *html;
@property(nonatomic,strong) id eventMonitor;
@property(nonatomic,strong) id mouseMonitor;
@property(nonatomic,strong) id localMouseMonitor;
@property(nonatomic,copy) AudioObjectPropertyListenerBlock audioListener;
@property(nonatomic) AudioDeviceID observedInput;
@property(nonatomic) BOOL background;
@property(nonatomic) BOOL recording;
@property(nonatomic) BOOL quitting;
@end
static MicApp *app;

@implementation MicApp

- (NSMenuItem *)menuItem:(NSString *)title selector:(SEL)selector {
    NSMenuItem *m=[[NSMenuItem alloc] initWithTitle:title action:selector keyEquivalent:@""];
    m.target=self;
    return m;
}
- (void)applicationDidFinishLaunching:(NSNotification *)notification {
    EventTypeSpec events[]={{kEventClassKeyboard,kEventHotKeyPressed},
                            {kEventClassKeyboard,kEventHotKeyReleased}};
    installed=InstallApplicationEventHandler(hotkey,2,events,NULL,NULL)==noErr;
    self.eventMonitor=[NSEvent addLocalMonitorForEventsMatchingMask:
        NSEventMaskKeyDown|NSEventMaskKeyUp|NSEventMaskFlagsChanged
        handler:^NSEvent *(NSEvent *event){return localKey(event);}];
    NSEventMask mouse=NSEventMaskOtherMouseDown|NSEventMaskOtherMouseUp;
    self.mouseMonitor=[NSEvent addGlobalMonitorForEventsMatchingMask:mouse handler:^(NSEvent *event){
        if (!app.recording) mouseShortcut(event);
    }];
    self.localMouseMonitor=[NSEvent addLocalMonitorForEventsMatchingMask:mouse handler:^NSEvent *(NSEvent *event){
        if (app.recording) {
            if (event.type==NSEventTypeOtherMouseDown && event.window==app.window) {
                int m=modifiers(event);
                NSString *js=[NSString stringWithFormat:@"window.recordMouse(%ld,%d,%d,%d,%d)",
                        (long)event.buttonNumber+1,!!(m&controlKey),!!(m&optionKey),!!(m&shiftKey),!!(m&cmdKey)];
                [app.web evaluateJavaScript:js completionHandler:nil];
                return nil;
            }
            return event;
        }
        return mouseShortcut(event) ? nil : event;
    }];
    self.item=[[NSStatusBar systemStatusBar] statusItemWithLength:NSSquareStatusItemLength];
    self.item.button.image=[NSImage imageWithSystemSymbolName:@"mic" accessibilityDescription:@"MicMute"];
    NSMenu *menu=[[NSMenu alloc] initWithTitle:@"MicMute"];
    menu.autoenablesItems=NO;
    self.status=[self menuItem:@"MicMute" selector:NULL];
    self.status.enabled=NO;
    self.toggle=[self menuItem:@"Переключить микрофон" selector:@selector(toggleMic:)];
    [menu addItem:self.status];
    [menu addItem:self.toggle];
    [menu addItem:[NSMenuItem separatorItem]];
    [menu addItem:[self menuItem:@"Открыть MicMute…" selector:@selector(show:)]];
    [menu addItem:[self menuItem:@"Завершить MicMute" selector:@selector(quit:)]];
    self.statusMenu=menu;
    self.item.button.target=self;
    self.item.button.action=@selector(statusClick:);
    [self.item.button sendActionOn:NSEventMaskLeftMouseUp|NSEventMaskRightMouseUp];
    NSNotificationCenter *nc=NSWorkspace.sharedWorkspace.notificationCenter;
    for (NSString *name in @[NSWorkspaceWillSleepNotification,NSWorkspaceSessionDidResignActiveNotification,NSWorkspaceScreensDidSleepNotification])
        [nc addObserver:self selector:@selector(suspend:) name:name object:nil];
    self.audioListener=^(UInt32 count, const AudioObjectPropertyAddress *addresses){
        action(@"audioChanged");
    };
    AudioObjectAddPropertyListenerBlock(kAudioObjectSystemObject,&defaultInput,
        dispatch_get_main_queue(),self.audioListener);
    [nc addObserver:self selector:@selector(wake:) name:NSWorkspaceDidWakeNotification object:nil];
    if (!self.background) [self show:nil];
    action(@"ready");
}
- (void)observeInput:(AudioDeviceID)device {
    if (device==self.observedInput || !self.audioListener) return;
    if (self.observedInput)
        AudioObjectRemovePropertyListenerBlock(self.observedInput,&inputMute,
            dispatch_get_main_queue(),self.audioListener);
    self.observedInput=0;
    if (device && AudioObjectAddPropertyListenerBlock(device,&inputMute,
            dispatch_get_main_queue(),self.audioListener)==noErr)
        self.observedInput=device;
}
- (void)applicationWillTerminate:(NSNotification *)note {
    [self observeInput:0];
    if (self.audioListener) AudioObjectRemovePropertyListenerBlock(kAudioObjectSystemObject,
        &defaultInput,dispatch_get_main_queue(),self.audioListener);
    [NSWorkspace.sharedWorkspace.notificationCenter removeObserver:self];
}
- (void)wake:(id)note { [self observeInput:0];action(@"ready"); }
- (void)applicationDidBecomeActive:(NSNotification *)note {action(@"ready");}
- (void)webViewWebContentProcessDidTerminate:(WKWebView *)web {
    if (web!=self.web) return;
    action(@"cancel");
    [web loadHTMLString:self.html baseURL:nil];
}
- (void)suspend:(id)note {memset(pressedKeys,0,sizeof(pressedKeys));action(@"stop");}
- (void)statusClick:(NSStatusBarButton *)button {
    NSEvent *event=NSApp.currentEvent;
    if (event.type==NSEventTypeRightMouseUp || (event.modifierFlags & NSEventModifierFlagControl) || !self.toggle.enabled) {
        [self.statusMenu popUpMenuPositioningItem:nil atLocation:NSMakePoint(0, NSMaxY(button.bounds)) inView:button];
    } else {
        action(@"toggle");
    }
}
- (void)toggleMic:(id)sender {action(@"toggle");}
- (void)quit:(id)sender { [NSApp terminate:nil]; }
- (NSApplicationTerminateReply)applicationShouldTerminate:(NSApplication *)sender {
    if (self.quitting) return NSTerminateNow;
    action(@"quit");
    return NSTerminateLater;
}
- (BOOL)applicationShouldHandleReopen:(NSApplication *)sender hasVisibleWindows:(BOOL)visible {
    [self show:nil];return YES;
}
- (BOOL)applicationShouldTerminateAfterLastWindowClosed:(NSApplication *)sender {return NO;}
- (void)windowWillClose:(NSNotification *)note {
    action(@"cancel");
    [self.web.configuration.userContentController removeScriptMessageHandlerForName:@"micmute"];
    self.web=nil;
    self.window=nil;
}
- (void)show:(id)sender {
    if (!self.window) {
        NSWindowStyleMask style=NSWindowStyleMaskTitled|NSWindowStyleMaskClosable|NSWindowStyleMaskMiniaturizable|NSWindowStyleMaskFullSizeContentView;
        self.window=[[NSWindow alloc] initWithContentRect:NSMakeRect(0,0,500,642) styleMask:style backing:NSBackingStoreBuffered defer:NO];
        self.window.title=@"MicMute";
        self.window.titleVisibility=NSWindowTitleHidden;
        self.window.titlebarAppearsTransparent=YES;
        self.window.releasedWhenClosed=NO;
        self.window.delegate=self;
        self.window.appearance=[NSAppearance appearanceNamed:NSAppearanceNameDarkAqua];
        self.window.backgroundColor=[NSColor colorWithSRGBRed:0.11 green:0.11 blue:0.145 alpha:1];
        WKWebViewConfiguration *config=[WKWebViewConfiguration new];
        config.websiteDataStore=WKWebsiteDataStore.nonPersistentDataStore;
        [config.userContentController addScriptMessageHandler:self name:@"micmute"];
        self.web=[[WKWebView alloc] initWithFrame:self.window.contentView.bounds configuration:config];
        self.web.navigationDelegate=self;
        self.web.underPageBackgroundColor=self.window.backgroundColor;
        self.window.contentView=self.web;
        [self.web loadHTMLString:self.html baseURL:nil];
        [self.window center];
    }
    [NSApp activateIgnoringOtherApps:YES];
    [self.window makeKeyAndOrderFront:nil];
}
- (void)userContentController:(WKUserContentController *)controller didReceiveScriptMessage:(WKScriptMessage *)msg {
    if (!msg.frameInfo.mainFrame || ![msg.body isKindOfClass:NSString.class])return;
    mmEvent((char *)[msg.body UTF8String]);
}
- (void)render:(NSString *)json {
    NSDictionary *d=[NSJSONSerialization JSONObjectWithData:[json dataUsingEncoding:NSUTF8StringEncoding] options:0 error:nil];
    [self observeInput:(AudioDeviceID)[d[@"id"] longLongValue]];
    self.recording=d[@"recording"]!=nil;
    BOOL unavailable=d[@"problem"]!=nil;
    BOOL muted=[d[@"muted"] boolValue];
    NSString *label=unavailable?@"Нет доступа к микрофону":muted?@"Микрофон выключен":@"Микрофон включён";
    NSString *symbol=unavailable?@"exclamationmark.triangle":muted?@"mic.slash.fill":@"mic.fill";
    NSImage *img=[NSImage imageWithSystemSymbolName:symbol accessibilityDescription:label];
    img.template=YES;
    self.item.button.image=img;
    self.item.button.contentTintColor=unavailable ? NSColor.systemOrangeColor :
        muted ? NSColor.systemRedColor : NSColor.systemMintColor;
    NSString *detail=[d[@"name"] length] ? [NSString stringWithFormat:@"%@ · %@",label,d[@"name"]] : label;
    self.item.button.toolTip=[detail stringByAppendingString:@"\nПравый клик — меню"];
    self.status.title=detail;
    self.toggle.enabled=!unavailable;
    self.toggle.title=muted?@"Включить микрофон":@"Выключить микрофон";
    if(self.web) [self.web evaluateJavaScript:[NSString stringWithFormat:@"window.receive && window.receive(%@)",json] completionHandler:nil];
}
@end

void mmRun(const char *html, int background) {
    @autoreleasepool {
        [NSApplication sharedApplication];
        [NSApp setActivationPolicy:NSApplicationActivationPolicyAccessory];
        app=[MicApp new];
        app.background=background!=0;
        app.html=[NSString stringWithUTF8String:html];
        NSApp.delegate=app;
        [NSApp run];
    }
}
void mmShow(void){dispatch_async(dispatch_get_main_queue(),^{[app show:nil];});}
void mmExit(void){
    dispatch_async(dispatch_get_main_queue(),^{
        app.quitting=YES;
        [NSApp replyToApplicationShouldTerminate:YES];
        [NSApp terminate:nil];
    });
}
void mmRender(const char *data, int hold, int hm, int toggle, int tm) {
    @autoreleasepool {
        NSString *json=[NSString stringWithUTF8String:data];
        dispatch_async(dispatch_get_main_queue(),^{
            if (!app.item) return;
            bindKeys(hold,hm,toggle,tm);
            [app render:json];
        });
    }
}
