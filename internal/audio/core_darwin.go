package audio

/*
#cgo LDFLAGS: -framework CoreAudio -framework CoreFoundation
#include <CoreAudio/CoreAudio.h>
#include <CoreFoundation/CoreFoundation.h>
#include <stdlib.h>

static OSStatus getDevice(AudioDeviceID *id){
 AudioObjectPropertyAddress addr={kAudioHardwarePropertyDefaultInputDevice,kAudioObjectPropertyScopeGlobal,kAudioObjectPropertyElementMain};
 UInt32 size=sizeof(*id);
 return AudioObjectGetPropertyData(kAudioObjectSystemObject,&addr,0,NULL,&size,id);
}
static void getName(AudioDeviceID id, char *buf,int len){
 AudioObjectPropertyAddress addr={kAudioObjectPropertyName,kAudioObjectPropertyScopeGlobal,kAudioObjectPropertyElementMain};
 CFStringRef str=NULL;
 UInt32 size=sizeof(str);
 if(AudioObjectGetPropertyData(id,&addr,0,NULL,&size,&str)==noErr && str){
  CFStringGetCString(str,buf,len,kCFStringEncodingUTF8);
  CFRelease(str);
 }
}
static OSStatus accessMute(AudioDeviceID id, UInt32 *value, int write){
 AudioObjectPropertyAddress addr={kAudioDevicePropertyMute,kAudioDevicePropertyScopeInput,kAudioObjectPropertyElementMain};
 UInt32 size=sizeof(*value);
 Boolean settable=0;
 if (!AudioObjectHasProperty(id,&addr) || AudioObjectIsPropertySettable(id,&addr,&settable)!=noErr || !settable) return -1;
 if(write)return AudioObjectSetPropertyData(id,&addr,0,NULL,size,value);
 return AudioObjectGetPropertyData(id,&addr,0,NULL,&size,value);
}
*/
import "C"

import (
	"errors"
	"fmt"
	"strconv"
	"time"

	"micmute/internal/engine"
)

type System struct{}

func audioError(code C.OSStatus) error {
	if code == -1 {
		return errors.New("этот вход не поддерживает системный mute. Выберите другой микрофон в настройках звука")
	}
	if code != 0 {
		return fmt.Errorf("ошибка Core Audio (%d)", int32(code))
	}
	return nil
}
func (System) Default() (d engine.Device, err error) {
	var dev C.AudioDeviceID
	if err = audioError(C.getDevice(&dev)); err != nil {
		return
	}
	if dev == 0 {
		return d, errors.New("в настройках macOS нет активного входа")
	}
	var name [1024]C.char
	C.getName(dev, &name[0], 1024)
	d.Name = C.GoString(&name[0])
	d.ID = strconv.FormatUint(uint64(dev), 10)
	var muted C.UInt32
	err = audioError(C.accessMute(dev, &muted, 0))
	d.Muted = muted != 0
	return
}
func (System) Set(id string, muted bool) error {
	num, err := strconv.ParseUint(id, 10, 32)
	if err != nil {
		return err
	}
	dev := C.AudioDeviceID(num)
	var value C.UInt32
	if muted {
		value = 1
	}
	if err = audioError(C.accessMute(dev, &value, 1)); err != nil {
		return err
	}
	// HAL writes may finish after AudioObjectSetPropertyData returns.
	for i := 0; i < 20; i++ {
		var current C.UInt32
		if err = audioError(C.accessMute(dev, &current, 0)); err != nil {
			return err
		}
		if current == value {
			return nil
		}
		time.Sleep(5 * time.Millisecond)
	}
	return errors.New("Core Audio не подтвердил переключение микрофона")
}
