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
static OSStatus listDevices(AudioDeviceID **devices, UInt32 *count){
 AudioObjectPropertyAddress addr={kAudioHardwarePropertyDevices,kAudioObjectPropertyScopeGlobal,kAudioObjectPropertyElementMain};
 UInt32 size=0;
 OSStatus err=AudioObjectGetPropertyDataSize(kAudioObjectSystemObject,&addr,0,NULL,&size);
 if(err || !size) return err;
 *devices=malloc(size);
 if(!*devices) return kAudioHardwareUnspecifiedError;
 err=AudioObjectGetPropertyData(kAudioObjectSystemObject,&addr,0,NULL,&size,*devices);
 if(!err) *count=size/sizeof(AudioDeviceID);
 return err;
}
static UInt32 channels(AudioDeviceID id){
 AudioObjectPropertyAddress addr={kAudioDevicePropertyStreamConfiguration,kAudioDevicePropertyScopeInput,kAudioObjectPropertyElementMain};
 UInt32 size=0, count=0;
 if(AudioObjectGetPropertyDataSize(id,&addr,0,NULL,&size) || !size) return 0;
 AudioBufferList *list=malloc(size);
 if(!list) return 0;
 if(!AudioObjectGetPropertyData(id,&addr,0,NULL,&size,list)){
  for(UInt32 i=0;i<list->mNumberBuffers;i++) count+=list->mBuffers[i].mNumberChannels;
 }
 free(list);
 return count;
}
static void getString(AudioDeviceID id, AudioObjectPropertySelector selector, char *buf,int len){
 AudioObjectPropertyAddress addr={selector,kAudioObjectPropertyScopeGlobal,kAudioObjectPropertyElementMain};
 CFStringRef str=NULL;
 UInt32 size=sizeof(str);
 if(AudioObjectGetPropertyData(id,&addr,0,NULL,&size,&str)==noErr && str){
  CFStringGetCString(str,buf,len,kCFStringEncodingUTF8);
  CFRelease(str);
 }
}
static OSStatus accessMute(AudioDeviceID id, UInt32 channel, UInt32 *value, int write){
 AudioObjectPropertyAddress addr={kAudioDevicePropertyMute,kAudioDevicePropertyScopeInput,channel};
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
	"unsafe"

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
func textProperty(id C.AudioDeviceID, key C.AudioObjectPropertySelector) string {
	var buf [2048]C.char
	C.getString(id, key, &buf[0], C.int(len(buf)))
	return C.GoString(&buf[0])
}

func (System) Read(preferred string) (d engine.Device, inputs []engine.Input, err error) {
	var def, selected C.AudioDeviceID
	defaultErr := audioError(C.getDevice(&def))
	var ids *C.AudioDeviceID
	var count C.UInt32
	err = audioError(C.listDevices(&ids, &count))
	defer C.free(unsafe.Pointer(ids))
	if err != nil {
		return
	}
	for _, id := range unsafe.Slice(ids, int(count)) {
		if C.channels(id) == 0 {
			continue
		}
		uid := textProperty(id, C.kAudioDevicePropertyDeviceUID)
		name := textProperty(id, C.kAudioObjectPropertyName)
		if name == "" {
			name = "Микрофон"
		}
		if uid != "" {
			inputs = append(inputs, engine.Input{ID: uid, Name: name, Default: id == def})
		}
		if (preferred == "" && id == def) || (preferred != "" && uid == preferred) {
			selected = id
			d.Name = name
			d.ID = strconv.FormatUint(uint64(id), 10)
		}
	}
	if selected == 0 {
		switch {
		case preferred != "":
			err = errors.New("выбранный микрофон недоступен. Подключите его или выберите другой вход")
		case defaultErr != nil:
			err = defaultErr
		default:
			err = errors.New("в настройках macOS нет активного входа")
		}
		return
	}
	_, d.Muted, err = muteChannels(selected)
	return
}

// Some USB devices expose only per-channel mute. Every input channel
// must be writable and muted before the indicator may show silence.
func muteChannels(dev C.AudioDeviceID) ([]C.UInt32, bool, error) {
	var value C.UInt32
	if status := C.accessMute(dev, 0, &value, 0); status != -1 {
		return []C.UInt32{0}, value != 0, audioError(status)
	}
	n := C.channels(dev)
	if n == 0 {
		return nil, false, audioError(-1)
	}
	var controls []C.UInt32
	all := true
	for i := C.UInt32(1); i <= n; i++ {
		if err := audioError(C.accessMute(dev, i, &value, 0)); err != nil {
			return nil, false, err
		}
		all = all && value != 0
		controls = append(controls, i)
	}
	return controls, all, nil
}
func (System) Set(id string, muted bool) error {
	num, err := strconv.ParseUint(id, 10, 32)
	if err != nil {
		return err
	}
	dev := C.AudioDeviceID(num)
	channels, _, err := muteChannels(dev)
	if err != nil {
		return err
	}
	err = writeChannels(dev, channels, muted)
	if err != nil && !muted {
		// Avoid leaving a partially opened device after a failed unmute.
		err = errors.Join(err, writeChannels(dev, channels, true))
	}
	return err
}

func writeChannels(dev C.AudioDeviceID, channels []C.UInt32, muted bool) error {
	var value C.UInt32
	if muted {
		value = 1
	}
	var failures error
	for _, ch := range channels {
		if err := audioError(C.accessMute(dev, ch, &value, 1)); err != nil {
			if !muted {
				return err
			}
			failures = errors.Join(failures, err)
		}
	}
	if failures != nil {
		return failures
	}
	// HAL writes may finish after AudioObjectSetPropertyData returns.
	for i := 0; i < 20; i++ {
		confirmed := true
		for _, ch := range channels {
			var current C.UInt32
			if err := audioError(C.accessMute(dev, ch, &current, 0)); err != nil {
				return err
			}
			confirmed = confirmed && current == value
		}
		if confirmed {
			return nil
		}
		time.Sleep(5 * time.Millisecond)
	}
	return errors.New("Core Audio не подтвердил переключение микрофона")
}
