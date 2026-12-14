#import <AppKit/AppKit.h>
int main(int argc, char **argv){
 @autoreleasepool {
  if(argc!=3)return 1;
  NSImage *img=[[NSImage alloc] initWithContentsOfFile:@(argv[1])];
  if(!img)return 2;
  NSMutableData *icns=[NSMutableData dataWithBytes:"icns\0\0\0\0" length:8];
  NSArray *types=@[@"icp4",@"icp5",@"icp6",@"ic07",@"ic08",@"ic09",@"ic10"];
  for(int n=0;n<types.count;n++){
   int dim=16<<n;
   NSBitmapImageRep *bmp=[[NSBitmapImageRep alloc] initWithBitmapDataPlanes:NULL pixelsWide:dim pixelsHigh:dim bitsPerSample:8 samplesPerPixel:4 hasAlpha:YES isPlanar:NO colorSpaceName:NSDeviceRGBColorSpace bytesPerRow:0 bitsPerPixel:0];
   [NSGraphicsContext setCurrentContext:[NSGraphicsContext graphicsContextWithBitmapImageRep:bmp]];
   [img drawInRect:NSMakeRect(0,0,dim,dim)];
   NSData *png=[bmp representationUsingType:NSBitmapImageFileTypePNG properties:@{}];
   UInt32 size=CFSwapInt32HostToBig((UInt32)png.length+8);
   [icns appendBytes:[types[n] UTF8String] length:4];
   [icns appendBytes:&size length:4];
   [icns appendData:png];
  }
  UInt32 size=CFSwapInt32HostToBig((UInt32)icns.length);
  [icns replaceBytesInRange:NSMakeRange(4,4) withBytes:&size];
  if(![icns writeToFile:@(argv[2]) atomically:YES])return 3;
 }
 return 0;
}
