package zte

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strings"
)

// objects is a parsed menuData answer: each OBJ_..._ID element holds a list
// of instances, and each instance is a list of ParaName/ParaValue pairs.
type objects map[string][]map[string]string

// first returns the first instance, or an empty one.
func first(list []map[string]string) map[string]string {
	if len(list) == 0 {
		return map[string]string{}
	}
	return list[0]
}

// parseObjects reads a menuData answer:
//
//	<ajax_response_xml_root>
//	  <IF_ERRORSTR>SUCC</IF_ERRORSTR>
//	  <OBJ_DEVINFO_ID><Instance>
//	    <ParaName>ModelName</ParaName><ParaValue>F1611A</ParaValue>
//	  </Instance></OBJ_DEVINFO_ID>
//	</ajax_response_xml_root>
func parseObjects(body []byte) (objects, error) {
	dec := xml.NewDecoder(bytes.NewReader(body))
	out := objects{}
	var (
		path     []string
		inst     map[string]string
		lastName string
		errStr   string
		text     strings.Builder
	)
	for {
		tok, err := dec.Token()
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			path = append(path, t.Name.Local)
			text.Reset()
			if t.Name.Local == "Instance" {
				inst = map[string]string{}
			}
		case xml.CharData:
			text.Write(t)
		case xml.EndElement:
			name := t.Name.Local
			switch {
			case name == "IF_ERRORSTR":
				errStr = strings.TrimSpace(text.String())
			case name == "ParaName":
				lastName = text.String()
			case name == "ParaValue" && inst != nil:
				inst[lastName] = text.String()
			case name == "Instance" && len(path) >= 2:
				obj := path[len(path)-2]
				out[obj] = append(out[obj], inst)
				inst = nil
			case strings.HasPrefix(name, "OBJ_"):
				if _, ok := out[name]; !ok {
					out[name] = nil // present but empty
				}
			}
			path = path[:len(path)-1]
			text.Reset()
		}
	}
	if len(path) != 0 {
		return nil, errors.New("truncated XML")
	}
	if errStr != "" && errStr != "SUCC" {
		return nil, fmt.Errorf("router error %q", errStr)
	}
	return out, nil
}

// xmlRootText reads an answer like <ajax_response_xml_root>123</ajax_response_xml_root>.
func xmlRootText(body []byte) (string, error) {
	var v struct {
		Text string `xml:",chardata"`
	}
	if err := xml.Unmarshal(body, &v); err != nil {
		return "", err
	}
	s := strings.TrimSpace(v.Text)
	if s == "" {
		return "", errors.New("empty answer")
	}
	return s, nil
}
