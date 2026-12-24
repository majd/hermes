package emulator

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

func (r *Runtime) networkMessageGroup5(receiver uint64, class, selector string, meta bool) bool {
	if meta {
		return false
	}
	object := r.objects[receiver]
	if r.networkTaskMessage(receiver, class, selector, object) {
		return true
	}
	return r.networkPropertyMessage(class, selector, object)
}

func (r *Runtime) networkTaskMessage(receiver uint64, class, selector string, object *Object) bool {
	if class == "NSURLSession" && selector == "dataTaskWithRequest:" {
		task := r.New("NSURLSessionDataTask", nil)
		r.objects[task].Properties = map[string]uint64{"currentRequest": r.arg(2), "originalRequest": r.arg(2), "session": receiver, "taskIdentifier": task, "state": 1}
		r.set(task)
		return true
	}
	if class == "NSURLSessionDataTask" && selector == "resume" {
		if object.Properties["state"] != 1 {
			panic("task resumed twice")
		}
		object.Properties["state"] = 0
		r.pending = append(r.pending, r.hostBlock(func() { r.performHTTP(receiver) }))
		r.set(0)
		return true
	}
	if (class == "NSURLSession" && (selector == "invalidateAndCancel" || selector == "finishTasksAndInvalidate")) || (class == "NSURLSessionDataTask" && selector == "cancel") {
		r.set(0)
		return true
	}
	return false
}

func (r *Runtime) networkPropertyMessage(class, selector string, object *Object) bool {
	if isNetworkPropertyClass(r, class) {
		if strings.HasPrefix(selector, "set") && strings.HasSuffix(selector, ":") && strings.Count(selector, ":") == 1 {
			key := selector[3 : len(selector)-1]
			if len(key) < 2 || key[1] < 'A' || key[1] > 'Z' {
				key = strings.ToLower(key[:1]) + key[1:]
			}
			object.Properties[key] = r.arg(2)
			r.set(0)
			return true
		}
		if value, ok := object.Properties[selector]; ok {
			r.set(value)
			return true
		}
	}
	return false
}

func isNetworkPropertyClass(r *Runtime, class string) bool {
	return class == "NSURLSession" || class == "NSURLSessionDataTask" || class == "NSHTTPURLResponse" || class == "NSURLResponse" || r.kindOf(class, "NSURLRequest")
}
func (r *Runtime) networkMessageGroup6(receiver uint64, class, selector string) bool {
	object := r.objects[receiver]
	_ = object

	if class == "NSHTTPCookie" {
		if selector == "initWithProperties:" {
			object.Value = r.cookieFromProperties(r.objects[r.arg(2)].Value.(map[string]uint64))
			r.set(receiver)
			return true
		}
		return r.cookiePropertyMessage(object.Value.(*http.Cookie), selector)
	}
	return false
}

func (r *Runtime) cookieFromProperties(fields map[string]uint64) *http.Cookie {
	cookie := &http.Cookie{Name: r.String(fields["Name"]), Value: r.String(fields["Value"]), Domain: r.String(fields["Domain"]), Path: r.String(fields["Path"])}
	if value := fields["Secure"]; value != 0 {
		cookie.Secure = strings.EqualFold(fmt.Sprint(r.objects[value].Value), "TRUE")
	}
	if value := fields["HttpOnly"]; value != 0 {
		cookie.HttpOnly = strings.EqualFold(fmt.Sprint(r.objects[value].Value), "TRUE")
	}
	if value := fields["Expires"]; value != 0 {
		cookie.Expires, _ = r.objects[value].Value.(time.Time)
	}
	return cookie
}

func (r *Runtime) cookiePropertyMessage(cookie *http.Cookie, selector string) bool {
	switch selector {
	case "properties":
		fields := map[string]any{"Name": cookie.Name, "Value": cookie.Value, "Domain": cookie.Domain, "Path": cookie.Path, "Created": time.Now().Unix() - 978307200}
		if cookie.Secure {
			fields["Secure"] = "TRUE"
		}
		if cookie.HttpOnly {
			fields["HttpOnly"] = "TRUE"
		}
		if cookie.Expires.IsZero() {
			fields["Discard"] = "TRUE"
		} else {
			fields["Expires"] = cookie.Expires
		}
		r.set(r.importValue(fields))
		return true
	case "name":
		r.set(r.New("NSString", cookie.Name))
		return true
	case "domain":
		r.set(r.New("NSString", cookie.Domain))
		return true
	case "path":
		r.set(r.New("NSString", cookie.Path))
		return true
	case "value":
		r.set(r.New("NSString", cookie.Value))
		return true
	case "expiresDate":
		if cookie.Expires.IsZero() {
			r.set(0)
		} else {
			r.set(r.New("NSDate", cookie.Expires))
		}
		return true
	case "isSessionOnly":
		r.set(boolValue(cookie.Expires.IsZero()))
		return true
	case "version":
		r.set(0)
		return true
	case "isSecure":
		r.set(boolValue(cookie.Secure))
		return true
	case "isHTTPOnly":
		r.set(boolValue(cookie.HttpOnly))
		return true
	}
	return false
}
func (r *Runtime) networkMessageGroup7(receiver uint64, class, selector string) bool {
	object := r.objects[receiver]
	_ = object

	if class == "NSURLQueryItem" && (selector == "name" || selector == "value") {
		r.set(object.Properties[selector])
		return true
	}
	return false
}
func (r *Runtime) networkMessageGroup8(receiver uint64, class, selector string) bool {
	object := r.objects[receiver]
	_ = object

	if class == "NSURLComponents" {
		if selector == "initWithURL:resolvingAgainstBaseURL:" {
			u, err := url.Parse(r.String(r.arg(2)))
			if err != nil {
				panic(err)
			}
			object.Value = u
			r.set(receiver)
			return true
		}
		u := object.Value.(*url.URL)
		return r.urlComponentMessage(u, selector)
	}
	return false
}

func (r *Runtime) urlComponentMessage(value *url.URL, selector string) bool {
	switch selector {
	case "setQuery:", "setPercentEncodedQuery:":
		value.RawQuery = ""
		value.ForceQuery = r.arg(2) != 0
		if r.arg(2) != 0 {
			value.RawQuery = r.String(r.arg(2))
			if selector == "setQuery:" {
				value.RawQuery = encodeComponentQuery(value.RawQuery)
			}
		}
		r.set(0)
		return true
	case "query", "percentEncodedQuery":
		if value.RawQuery == "" && !value.ForceQuery {
			r.set(0)
		} else {
			query := value.RawQuery
			if selector == "query" {
				var err error
				query, err = url.PathUnescape(query)
				if err != nil {
					panic("invalid URL query encoding")
				}
			}
			r.set(r.New("NSString", query))
		}
		return true
	case "setFragment:":
		value.Fragment = r.String(r.arg(2))
		value.RawFragment = ""
		r.set(0)
		return true
	case "URL":
		r.set(r.New("NSURL", value.String()))
		return true
	case "queryItems", "percentEncodedQueryItems":
		r.set(r.New("NSArray", r.urlQueryItems(value.RawQuery, selector == "queryItems")))
		return true
	case "setQueryItems:", "setPercentEncodedQueryItems:":
		value.RawQuery = r.joinURLQueryItems(r.arg(2), selector == "setPercentEncodedQueryItems:")
		r.set(0)
		return true
	}
	return false
}

func (r *Runtime) urlQueryItems(query string, decode bool) []uint64 {
	items := []uint64{}
	for part := range strings.SplitSeq(query, "&") {
		if part == "" {
			continue
		}
		key, value, hasValue := strings.Cut(part, "=")
		if decode {
			key, _ = url.QueryUnescape(strings.ReplaceAll(key, "+", "%2B"))
			value, _ = url.QueryUnescape(strings.ReplaceAll(value, "+", "%2B"))
		}
		item := r.New("NSURLQueryItem", nil)
		r.objects[item].Properties["name"] = r.New("NSString", key)
		if hasValue {
			r.objects[item].Properties["value"] = r.New("NSString", value)
		}
		items = append(items, item)
	}
	return items
}

func (r *Runtime) joinURLQueryItems(address uint64, encoded bool) string {
	if address == 0 {
		return ""
	}
	parts := []string{}
	for _, item := range r.objects[address].Value.([]uint64) {
		properties := r.objects[item].Properties
		name, value := r.String(properties["name"]), r.String(properties["value"])
		if !encoded {
			name = strings.ReplaceAll(url.QueryEscape(name), "+", "%20")
			value = strings.ReplaceAll(url.QueryEscape(value), "+", "%20")
		}
		if properties["value"] != 0 {
			name += "=" + value
		}
		parts = append(parts, name)
	}
	return strings.Join(parts, "&")
}
func (r *Runtime) networkMessageGroup9(receiver uint64, class, selector string, meta bool) bool {
	object := r.objects[receiver]
	_ = object

	if !meta && class == "NSURL" {
		u, err := url.Parse(object.Value.(string))
		if err != nil {
			panic(err)
		}
		switch selector {
		case "URLByAppendingPathComponent:", "URLByAppendingPathComponent:isDirectory:":
			value, err := url.JoinPath(u.String(), r.String(r.arg(2)))
			if err != nil {
				panic(err)
			}
			r.set(r.New("NSURL", value))
			return true
		case "fileSystemRepresentation":
			value := append([]byte(u.Path), 0)
			p := r.alloc(uint64(len(value)))
			_ = r.MemWrite(p, value)
			r.set(p)
			return true
		case "isFileURL":
			r.set(boolValue(u.Scheme == "file"))
			return true
		case "fragment":
			if u.Fragment == "" {
				r.set(0)
			} else {
				r.set(r.New("NSString", u.Fragment))
			}
			return true
		case "host":
			r.set(r.New("NSString", u.Hostname()))
			return true
		case "scheme":
			r.set(r.New("NSString", u.Scheme))
			return true
		case "query":
			r.set(r.New("NSString", u.RawQuery))
			return true
		}
	}
	return false
}
func (r *Runtime) networkMessageGroup10(receiver uint64, class, selector string) bool {
	object := r.objects[receiver]
	_ = object

	if class == "NSData" || class == "NSMutableData" {
		switch selector {
		case "bytes":
			data, _ := object.Value.([]byte)
			p := r.alloc(uint64(len(data)))
			_ = r.MemWrite(p, data)
			r.set(p)
			return true
		case "appendBytes:length:":
			size := r.arg(3)
			if size > 32<<20 {
				panic("data append exceeds budget")
			}
			other, err := r.engine.MemRead(r.arg(2), size)
			if err != nil {
				panic(err)
			}
			data, _ := object.Value.([]byte)
			data = append(data, other...)
			object.Value = data
			r.set(0)
			return true
		case "appendData:":
			other := r.objects[r.arg(2)].Value.([]byte)
			data, _ := object.Value.([]byte)
			data = append(data, other...)
			object.Value = data
			r.set(0)
			return true
		}
	}
	return false
}
