package auth

import (
	"iptv-spider-sh/model"
	"reflect"
	"strings"
)

func GetChannelFormString(c string) model.Channel {
	data := map[string]interface{}{}
	sp := strings.Split(c, ",")
	for _, s := range sp {
		kv := strings.SplitN(s, "=", 2)
		if len(kv) != 2 {
			continue
		}
		key := strings.TrimSpace(kv[0])
		if key == "" {
			continue
		}
		data[key] = strings.Trim(strings.TrimSpace(kv[1]), `"`)
	}
	ch := model.Channel{}
	channelBindFormMap(data, &ch)
	return ch
}

func channelBindFormMap(data map[string]interface{}, dst interface{}) {
	rType := reflect.TypeOf(dst)
	rVal := reflect.ValueOf(dst)
	if rType.Kind() != reflect.Pointer || rVal.IsNil() {
		return
	}
	rType = rType.Elem()
	rVal = rVal.Elem()

	for i := 0; i < rType.NumField(); i++ {
		t := rType.Field(i)
		f := rVal.Field(i)
		key := t.Tag.Get("key")
		if key == "" || key == "-" {
			continue
		}
		if v, ok := data[key]; ok {
			dataType := reflect.TypeOf(v)
			structType := f.Type()
			if structType == dataType {
				f.Set(reflect.ValueOf(v))
			} else if dataType.ConvertibleTo(structType) {
				f.Set(reflect.ValueOf(v).Convert(structType))
			}
		}
	}
}
