package emulator

import (
	"bytes"
	"io"
	"maps"
	"math"
	"net/http"
	"net/url"
	"strings"

	"github.com/majd/hermes/internal/pins"
)

func encodeComponentQuery(query string) string {
	const hexadecimal = "0123456789ABCDEF"
	var encoded strings.Builder
	for index := 0; index < len(query); index++ {
		character := query[index]
		if character >= 'a' && character <= 'z' || character >= 'A' && character <= 'Z' ||
			character >= '0' && character <= '9' || strings.IndexByte("-._~!$&'()*+,;=:@/?", character) >= 0 {
			encoded.WriteByte(character)
		} else {
			encoded.WriteByte('%')
			encoded.WriteByte(hexadecimal[character>>4])
			encoded.WriteByte(hexadecimal[character&15])
		}
	}
	return encoded.String()
}

func (r *Runtime) validJSONObject(address uint64, top bool, depth int) bool {
	if depth > 64 {
		return false
	}
	object := r.objects[address]
	if object == nil {
		return false
	}
	switch value := object.Value.(type) {
	case map[string]uint64:
		return r.validJSONChildren(value, depth)
	case []uint64:
		return strings.Contains(object.Class, "Array") && r.validJSONItems(value, depth)
	case string, bool, int64:
		return !top
	case float64:
		return !top && !math.IsInf(value, 0) && !math.IsNaN(value)
	default:
		return !top && object.Class == "NSNull"
	}
}

func (r *Runtime) validJSONChildren(values map[string]uint64, depth int) bool {
	for _, child := range values {
		if !r.validJSONObject(child, false, depth+1) {
			return false
		}
	}
	return true
}

func (r *Runtime) validJSONItems(values []uint64, depth int) bool {
	for _, child := range values {
		if !r.validJSONObject(child, false, depth+1) {
			return false
		}
	}
	return true
}
func (r *Runtime) performHTTP(task uint64) {
	t := r.objects[task]
	req := r.objects[t.Properties["currentRequest"]]
	request, source := r.transportRequest(req)
	response, err := r.transport(request)
	if err != nil {
		r.transportError = err
		panic("Store HTTP transport failed")
	}
	redirect := isHTTPRedirect(response.StatusCode)
	data := r.captureHTTPResponse(response, redirect)
	result := r.responseObject(req, response)
	t.Properties["response"] = result
	r.deliverHTTP(task, t, req, source, response, result, data, redirect)
}

func (r *Runtime) transportRequest(req *Object) (*http.Request, *url.URL) {
	endpoint := r.String(req.Properties["URL"])
	u, err := url.Parse(endpoint)
	if err != nil || !allowedURL(u, r.authRequest || !r.streamResponse) {
		panic("unsupported transport URL")
	}
	var body []byte
	if p := req.Properties["HTTPBody"]; p != 0 {
		body = r.objects[p].Value.([]byte)
	}
	request, err := http.NewRequestWithContext(r.ctx, r.String(req.Properties["HTTPMethod"]), endpoint, bytes.NewReader(body))
	if err != nil {
		panic("cannot construct transport request")
	}
	if p := req.Properties["allHTTPHeaderFields"]; p != 0 {
		for k, v := range r.objects[p].Value.(map[string]uint64) {
			request.Header.Set(k, r.String(v))
		}
	}
	return request, u
}

func isHTTPRedirect(status int) bool {
	return status == http.StatusMovedPermanently || status == http.StatusFound || status == http.StatusSeeOther || status == http.StatusTemporaryRedirect || status == http.StatusPermanentRedirect
}

func (r *Runtime) captureHTTPResponse(response *http.Response, redirect bool) []byte {
	if r.streamResponse && !redirect {
		r.lastResponse = response
		return nil
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, (32<<20)+1))
	_ = response.Body.Close()
	if err != nil {
		r.transportError = err
		panic("Store HTTP response read failed")
	}
	if len(data) > 32<<20 {
		panic("Store API response exceeds size limit")
	}
	copied := *response
	copied.Header = response.Header.Clone()
	copied.Body = io.NopCloser(bytes.NewReader(data))
	r.lastResponse = &copied
	return data
}

func (r *Runtime) responseObject(req *Object, response *http.Response) uint64 {
	headers := map[string]uint64{}
	for k, v := range response.Header {
		headers[k] = r.New("NSString", strings.Join(v, ", "))
	}
	headerObject := r.New("NSDictionary", headers)
	if r.responseHeaders == nil {
		r.responseHeaders = map[uint64]http.Header{}
	}
	r.responseHeaders[headerObject] = response.Header.Clone()
	result := r.New("NSHTTPURLResponse", nil)
	r.objects[result].Properties = map[string]uint64{"statusCode": uint64(response.StatusCode), "allHeaderFields": headerObject, "URL": req.Properties["URL"], "MIMEType": r.New("NSString", strings.Split(response.Header.Get("Content-Type"), ";")[0]), "expectedContentLength": uint64(response.ContentLength)}
	return result
}

func (r *Runtime) deliverHTTP(task uint64, t, req *Object, source *url.URL, response *http.Response, result uint64, data []byte, redirect bool) {
	session := t.Properties["session"]
	delegate := r.objects[session].Properties["delegate"]
	completion := r.responseCompletion(session, task, delegate, t, data)
	deliver := func() {
		r.delegateCall(delegate, "URLSession:dataTask:didReceiveResponse:completionHandler:", []uint64{session, task, result, completion}, func() { r.set(0) })
	}
	if redirect && !r.noRedirects && r.deliverRedirect(task, session, delegate, result, t, req, source, response, deliver) {
		return
	}
	deliver()
}

func (r *Runtime) responseCompletion(session, task, delegate uint64, state *Object, data []byte) uint64 {
	return r.hostBlock(func() {
		if r.arg(1) != 1 {
			panic("framework rejected response")
		}
		r.pending = append(r.pending, r.hostBlock(func() {
			r.delegateCall(delegate, "URLSession:dataTask:didReceiveData:", []uint64{session, task, r.New("NSData", data)}, func() {
				r.pending = append(r.pending, r.hostBlock(func() {
					state.Properties["state"] = 3
					r.delegateCall(delegate, "URLSession:task:didCompleteWithError:", []uint64{session, task, 0}, func() { r.set(0) })
				}))
				r.set(0)
			})
		}))
		r.set(0)
	})
}

func (r *Runtime) deliverRedirect(task, session, delegate, result uint64, state, request *Object, source *url.URL, response *http.Response, deliver func()) bool {
	destination, err := response.Location()
	if err != nil {
		return false
	}
	if state.Properties["redirectCount"] >= 4 {
		panic("redirect limit exceeded")
	}
	if !r.validRedirect(destination, response.StatusCode) {
		panic("invalid Store redirect destination")
	}
	proposed := r.redirectRequest(request, source, destination, response.StatusCode)
	completion := r.hostBlock(func() {
		next := r.arg(1)
		if next == 0 {
			deliver()
			return
		}
		if r.objects[next] == nil {
			panic("invalid redirected request")
		}
		state.Properties["currentRequest"] = next
		state.Properties["redirectCount"]++
		r.queuePending(r.hostBlock(func() { r.performHTTP(task) }), 0)
		r.set(0)
	})
	r.delegateCall(delegate, "URLSession:task:willPerformHTTPRedirection:newRequest:completionHandler:", []uint64{session, task, result, proposed, completion}, func() { r.set(0) })
	return true
}

func (r *Runtime) redirectRequest(request *Object, source, destination *url.URL, status int) uint64 {
	proposed := r.New("NSMutableURLRequest", nil)
	properties := r.objects[proposed].Properties
	maps.Copy(properties, request.Properties)
	properties["URL"] = r.New("NSURL", destination.String())
	fields := map[string]uint64{}
	if headers := request.Properties["allHTTPHeaderFields"]; headers != 0 {
		maps.Copy(fields, r.objects[headers].Value.(map[string]uint64))
	}
	if destination.Hostname() != source.Hostname() {
		for _, k := range []string{"Authorization", "Cookie", "X-Token", "X-Dsid", "Icloud-Dsid"} {
			delete(fields, k)
		}
	}
	if status == http.StatusSeeOther || ((status == http.StatusMovedPermanently || status == http.StatusFound) && r.String(request.Properties["HTTPMethod"]) == "POST") {
		properties["HTTPMethod"] = r.New("NSString", "GET")
		properties["HTTPBody"] = 0
		delete(fields, "Content-Length")
		delete(fields, "Content-Type")
	}
	properties["allHTTPHeaderFields"] = r.New("NSMutableDictionary", fields)
	return proposed
}

func (r *Runtime) validRedirect(destination *url.URL, status int) bool {
	if !allowedURL(destination, r.authRequest || !r.streamResponse) {
		return false
	}
	if !r.authRequest {
		return true
	}
	return status != http.StatusSeeOther && (destination.Port() == "" || destination.Port() == "443") && destination.RawPath == "" && strings.HasSuffix(destination.Hostname(), pins.PrivateAppStoreAPIDomain) && strings.TrimRight(destination.Path, "/") == pins.PrivateAppStoreAuthPath
}
func (r *Runtime) delegateCall(receiver uint64, selector string, args []uint64, after func()) {
	obj := r.objects[receiver]
	if obj == nil {
		panic("missing transport delegate")
	}
	entry := r.lookup(obj.Class, selector, false)
	if entry == 0 {
		forward := r.lookup(obj.Class, "forwardingTargetForSelector:", false)
		if forward == 0 {
			panic("missing transport delegate method " + selector)
		}
		r.callbackFunction(forward, []uint64{receiver, r.selector("forwardingTargetForSelector:"), r.selector(selector)}, func() {
			target := r.arg(0)
			if target == 0 || target == receiver {
				panic("transport delegate cannot forward " + selector)
			}
			r.delegateCall(target, selector, args, after)
		})
		return
	}
	r.callbackFunction(entry, append([]uint64{receiver, r.selector(selector)}, args...), after)
}

func (r *Runtime) parserError(out uint64) {
	if out == 0 {
		return
	}
	errorObject := r.New("NSError", map[string]uint64{"domain": r.New("NSString", "NSCocoaErrorDomain"), "code": r.New("NSNumber", int64(3840)), "userInfo": r.New("NSDictionary", map[string]uint64{})})
	r.write64(out, errorObject)
}
