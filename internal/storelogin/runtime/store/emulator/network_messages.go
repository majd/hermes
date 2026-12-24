package emulator

import (
	"encoding/json"
	"maps"
	"math"
	"net/http"
	"net/url"
	"strings"

	"github.com/majd/hermes/internal/sap/unicorn"
	"howett.net/plist"
)

func (r *Runtime) networkMessage(receiver uint64, class, selector string, meta bool) bool {
	if r.networkMessageRoute1(receiver, class, selector, meta) {
		return true
	}
	if r.networkMessageRoute2(receiver, class, selector, meta) {
		return true
	}
	return false

}
func (r *Runtime) networkMessageRoute1(receiver uint64, class, selector string, meta bool) bool {
	if r.networkMessageGroup1(receiver, class, selector, meta) {
		return true
	}
	if r.networkMessageGroup2(class, selector, meta) {
		return true
	}
	if r.networkMessageGroup3(receiver, class, selector) {
		return true
	}
	if r.networkMessageGroup4(receiver, class, selector) {
		return true
	}
	if r.networkMessageGroup5(receiver, class, selector, meta) {
		return true
	}
	if r.networkMessageGroup6(receiver, class, selector) {
		return true
	}
	if r.networkMessageGroup7(receiver, class, selector) {
		return true
	}
	if r.networkMessageGroup8(receiver, class, selector) {
		return true
	}
	return false
}
func (r *Runtime) networkMessageRoute2(receiver uint64, class, selector string, meta bool) bool {
	if r.networkMessageGroup9(receiver, class, selector, meta) {
		return true
	}
	if r.networkMessageGroup10(receiver, class, selector) {
		return true
	}
	return false
}
func (r *Runtime) networkMessageGroup1(receiver uint64, class, selector string, meta bool) bool {
	if meta {
		return false
	}
	if class == "NSURLSessionConfiguration" && isSessionConfigurationDefault(selector) {
		r.set(0)
		return true
	}
	if class == "NSHTTPURLResponse" && selector == "_CFURLResponse" {
		r.set(receiver)
		return true
	}
	if class == "NSURLSessionDataTask" && selector == "_timingData" {
		r.set(0)
		return true
	}
	if class == "AKAppleIDSession" && selector == "handleResponse:forRequest:shouldRetry:" {
		status := r.objects[r.arg(2)].Properties["statusCode"]
		switch status {
		case 431, 433, 434, 441, 442, 443, 444:
			panic("AuthKit anisette challenge is not supported")
		}
		if out := r.arg(4); out != 0 {
			if err := r.MemWrite(out, []byte{0}); err != nil {
				panic(err)
			}
		}
		r.set(0)
		return true
	}
	return false
}

func isSessionConfigurationDefault(selector string) bool {
	return selector == "_allowsTCPFastOpen" || selector == "_allowsTLSSessionTickets" || selector == "URLCache"
}
func (r *Runtime) networkMessageGroup2(class, selector string, meta bool) bool {
	if !meta {
		return false
	}
	if r.networkFoundationFactory(class, selector) {
		return true
	}
	switch class {
	case "NSHTTPCookie":
		return r.cookieFactoryMessage(selector)
	case "NSURLSession":
		if selector == "sessionWithConfiguration:delegate:delegateQueue:" {
			session := r.New("NSURLSession", nil)
			r.objects[session].Properties = map[string]uint64{"configuration": r.arg(2), "delegate": r.arg(3), "delegateQueue": r.arg(4)}
			r.set(session)
			return true
		}
	case "NSURLRequest", "NSMutableURLRequest":
		if selector == "requestWithURL:" {
			req := r.New(class, nil)
			r.objects[req].Properties = map[string]uint64{"URL": r.arg(2), "HTTPMethod": r.New("NSString", "GET"), "allHTTPHeaderFields": r.New("NSMutableDictionary", map[string]uint64{})}
			r.set(req)
			return true
		}
	case "NSPropertyListSerialization":
		return r.propertyListSerializationMessage(selector)
	}
	return false
}

func (r *Runtime) networkFoundationFactory(class, selector string) bool {
	switch class {
	case "NSURLComponents":
		if selector == "componentsWithURL:resolvingAgainstBaseURL:" {
			value, err := url.Parse(r.String(r.arg(2)))
			if err != nil {
				r.set(0)
			} else {
				r.set(r.New("NSURLComponents", value))
			}
			return true
		}
	case "NSURLCache":
		if selector == "sharedURLCache" {
			r.set(0)
			return true
		}
	case "NSJSONSerialization":
		return r.jsonSerializationMessage(selector)
	case "NSURLQueryItem":
		if selector == "queryItemWithName:value:" {
			item := r.New(class, nil)
			r.objects[item].Properties = map[string]uint64{"name": r.arg(2), "value": r.arg(3)}
			r.set(item)
			return true
		}
	}
	return false
}

func (r *Runtime) jsonSerializationMessage(selector string) bool {
	switch selector {
	case "isValidJSONObject:":
		r.set(boolValue(r.validJSONObject(r.arg(2), true, 0)))
	case "JSONObjectWithData:options:error:":
		var value any
		if err := json.Unmarshal(r.objects[r.arg(2)].Value.([]byte), &value); err != nil {
			r.parserError(r.arg(4))
			r.set(0)
		} else {
			r.set(r.importValue(value))
		}
	default:
		return false
	}
	return true
}

func (r *Runtime) cookieFactoryMessage(selector string) bool {
	switch selector {
	case "cookieWithProperties:":
		r.set(r.New("NSHTTPCookie", r.cookieFromProperties(r.objects[r.arg(2)].Value.(map[string]uint64))))
	case "requestHeaderFieldsWithCookies:":
		request := &http.Request{Header: http.Header{}}
		for _, item := range r.objects[r.arg(2)].Value.([]uint64) {
			request.AddCookie(r.objects[item].Value.(*http.Cookie))
		}
		fields := map[string]uint64{}
		if value := request.Header.Get("Cookie"); value != "" {
			fields["Cookie"] = r.New("NSString", value)
		}
		r.set(r.New("NSDictionary", fields))
	case "cookiesWithResponseHeaderFields:forURL:":
		r.set(r.New("NSArray", r.responseCookies(r.arg(2), r.arg(3))))
	default:
		return false
	}
	return true
}

func (r *Runtime) responseCookies(headersAddress, urlAddress uint64) []uint64 {
	headers := http.Header{}
	for key, value := range r.objects[headersAddress].Value.(map[string]uint64) {
		headers.Set(key, r.String(value))
	}
	if raw := r.responseHeaders[headersAddress]; raw != nil {
		headers = raw.Clone()
	}
	cookies := (&http.Response{Header: headers}).Cookies()
	items := make([]uint64, 0, len(cookies))
	origin, _ := url.Parse(r.String(urlAddress))
	for _, cookie := range cookies {
		if cookie.Domain == "" {
			cookie.Domain = origin.Hostname()
		} else if !strings.HasPrefix(cookie.Domain, ".") {
			cookie.Domain = "." + cookie.Domain
		}
		if cookie.Path == "" {
			cookie.Path = "/"
		}
		items = append(items, r.New("NSHTTPCookie", cookie))
	}
	return items
}

func (r *Runtime) propertyListSerializationMessage(selector string) bool {
	switch selector {
	case "propertyList:isValidForFormat:":
		v, err := r.Export(r.arg(2))
		if err == nil {
			_, err = plist.Marshal(v, plist.XMLFormat)
		}
		r.set(boolValue(err == nil))
	case "propertyListWithData:options:format:error:":
		var v any
		_, err := plist.Unmarshal(r.objects[r.arg(2)].Value.([]byte), &v)
		if err != nil {
			r.parserError(r.arg(5))
			r.set(0)
			return true
		}
		r.set(r.importValue(v))
	case "dataWithPropertyList:format:options:error:":
		v, err := r.Export(r.arg(2))
		if err != nil {
			panic(err)
		}
		format := plist.XMLFormat
		if r.arg(3) == 200 {
			format = plist.BinaryFormat
		}
		data, err := plist.Marshal(v, format)
		if err != nil {
			panic(err)
		}
		r.set(r.New("NSData", data))
	default:
		return false
	}
	return true
}
func (r *Runtime) networkMessageGroup3(receiver uint64, class, selector string) bool {
	object := r.objects[receiver]
	_ = object

	if selector == "initWithIndexesInRange:" && class == "NSIndexSet" {
		object.Value = [2]uint64{r.arg(2), r.arg(3)}
		r.set(receiver)
		return true
	}
	if selector == "containsIndex:" && class == "NSIndexSet" {
		v := object.Value.([2]uint64)
		r.set(boolValue(r.arg(2) >= v[0] && r.arg(2)-v[0] < v[1]))
		return true
	}
	if selector == "initWithURL:" && r.kindOf(class, "NSURLRequest") {
		_ = r.engine.RegWrite(unicorn.RegX3, 0)
		_ = r.engine.RegWrite(40, math.Float64bits(60))
		r.message(receiver, "initWithURL:cachePolicy:timeoutInterval:", false)
		return true
	}
	if selector == "initWithURL:cachePolicy:timeoutInterval:" && r.kindOf(class, "NSURLRequest") {
		object.Properties = map[string]uint64{"URL": r.arg(2), "cachePolicy": r.arg(3), "HTTPMethod": r.New("NSString", "GET"), "allHTTPHeaderFields": r.New("NSMutableDictionary", map[string]uint64{})}
		r.set(receiver)
		return true
	}
	if class == "NSHTTPURLResponse" && selector == "valueForHTTPHeaderField:" {
		fields := r.objects[object.Properties["allHeaderFields"]].Value.(map[string]uint64)
		for k, v := range fields {
			if strings.EqualFold(k, r.String(r.arg(2))) {
				r.set(v)
				return true
			}
		}
		r.set(0)
		return true
	}
	return false
}
func (r *Runtime) networkMessageGroup4(receiver uint64, class, selector string) bool {
	object := r.objects[receiver]
	_ = object

	if r.kindOf(class, "NSURLRequest") {
		switch selector {
		case "HTTPBody", "HTTPBodyStream":
			r.set(object.Properties[selector])
			return true
		case "copy", "copyWithZone:", "mutableCopy", "mutableCopyWithZone:":
			r.copyURLRequest(receiver, class, selector, object)
			return true
		case "_CFURLRequest":
			r.set(receiver)
			return true
		case "_initWithCFURLRequest:":
			source := r.objects[r.arg(2)]
			object.Properties = map[string]uint64{}
			maps.Copy(object.Properties, source.Properties)
			if h := object.Properties["allHTTPHeaderFields"]; h != 0 {
				object.Properties["allHTTPHeaderFields"] = r.foundationCopy(h, true)
			}
			r.set(receiver)
			return true
		case "setValue:forHTTPHeaderField:", "addValue:forHTTPHeaderField:":
			if object.Properties["allHTTPHeaderFields"] == 0 {
				object.Properties["allHTTPHeaderFields"] = r.New("NSMutableDictionary", map[string]uint64{})
			}
			fields := r.objects[object.Properties["allHTTPHeaderFields"]].Value.(map[string]uint64)
			key := http.CanonicalHeaderKey(r.String(r.arg(3)))
			if r.arg(2) == 0 {
				delete(fields, key)
			} else {
				fields[key] = r.arg(2)
			}
			r.set(0)
			return true
		case "valueForHTTPHeaderField:":
			fields := r.objects[object.Properties["allHTTPHeaderFields"]].Value.(map[string]uint64)
			r.set(fields[http.CanonicalHeaderKey(r.String(r.arg(2)))])
			return true
		}
	}
	return false
}

func (r *Runtime) copyURLRequest(receiver uint64, class, selector string, object *Object) {
	if selector == "copy" || selector == "mutableCopy" {
		zone := selector + "WithZone:"
		if entry := r.lookup(class, zone, false); entry != 0 {
			_ = r.engine.RegWrite(unicorn.RegX2, 0)
			r.jump(entry, receiver, zone)
			return
		}
	}
	copied := r.New(class, object.Value)
	maps.Copy(r.objects[copied].Properties, object.Properties)
	if headers := object.Properties["allHTTPHeaderFields"]; headers != 0 {
		r.objects[copied].Properties["allHTTPHeaderFields"] = r.foundationCopy(headers, true)
	}
	r.set(copied)
}
