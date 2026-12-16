package probe

import (
	"encoding/json"
	"os"
	"strings"
	"time"
)

// Status is the verdict for one service over one route.
type Status string

const (
	OK       Status = "ok"
	Blocked  Status = "blocked"  // the service refused us: sanctions / region / datacenter IP
	Filtered Status = "filtered" // the network path is cut: reset, timeout, DNS hijack
	Down     Status = "down"     // other errors (or the route itself failed)
	Unknown  Status = "unknown"  // reachable, but we can't tell without credentials
)

type Category string

const (
	Dev Category = "dev"
	AI  Category = "ai"
)

type Service struct {
	Name     string
	Category Category
	Check    func(r Route) Result
}

type Result struct {
	Status  Status
	Code    int
	Latency time.Duration
	Detail  string
}

// simple builds a check that is OK on any of the expected codes.
func simple(url string, okCodes ...int) func(Route) Result {
	return func(r Route) Result {
		res := Get(r.Client(10*time.Second), "GET", url, nil, nil)
		return judge(res, okCodes, nil)
	}
}

// judge turns a raw response into a verdict. `blockedBody` substrings mark a region block even on non-403 codes.
func judge(res Response, okCodes []int, blockedBody []string) Result {
	out := Result{Code: res.Code, Latency: res.Latency}
	if res.Err != nil {
		out.Detail = string(res.ErrKind)
		switch res.ErrKind {
		case ErrTimeout, ErrReset, ErrDNS:
			out.Status = Filtered
		default:
			out.Status = Down
		}
		return out
	}
	body := strings.ToLower(res.Body)
	for _, b := range blockedBody {
		if strings.Contains(body, b) {
			out.Status, out.Detail = Blocked, "region"
			return out
		}
	}
	for _, c := range okCodes {
		if res.Code == c {
			out.Status = OK
			return out
		}
	}
	switch res.Code {
	case 403, 451:
		out.Status = Blocked
	default:
		out.Status = Down
	}
	return out
}

var regionPhrases = []string{
	"unsupported_country", "not available in your country", "location is not supported",
	"not supported in your region", "unsupported region", "export control", "sanction",
}

// Services are ordered as they appear in the report.
var Services = []Service{
	{"GitHub", Dev, simple("https://api.github.com/zen", 200)},
	{"npm", Dev, simple("https://registry.npmjs.org/-/ping", 200)},
	{"PyPI", Dev, simple("https://pypi.org/simple/pip/", 200)},
	{"Docker Hub", Dev, dockerHub},
	{"Go modules", Dev, simple("https://proxy.golang.org/golang.org/x/text/@v/list", 200)},
	{"Google Maven (Android)", Dev, simple("https://dl.google.com/dl/android/maven2/androidx/core/core/maven-metadata.xml", 200)},
	{"Gradle", Dev, simple("https://services.gradle.org/versions/current", 200)},
	{"pub.dev / Flutter", Dev, simple("https://pub.dev/api/packages/http", 200)},
	{"Hugging Face", Dev, simple("https://huggingface.co/api/models?limit=1", 200)},
	{"Gemini API", AI, gemini},
	{"OpenAI API", AI, openai},
	{"Anthropic API", AI, keyless("https://api.anthropic.com/v1/models", 401)},
}

// keyless calls an authenticated endpoint without a key: "401 unauthorized" proves we're allowed in;
// a 403 with a region message proves we're not.
func keyless(url string, okCode int) func(Route) Result {
	return func(r Route) Result {
		res := Get(r.Client(10*time.Second), "GET", url, nil, nil)
		return judge(res, []int{okCode, 200}, regionPhrases)
	}
}

// openai: without a key the API answers 401 even from Iran (seen in a real test), so the
// region check only happens on authenticated calls. Keyless 401 is therefore "unknown", not "ok".
func openai(r Route) Result {
	c := r.Client(10 * time.Second)
	if key := os.Getenv("OPENAI_API_KEY"); key != "" {
		res := Get(c, "GET", "https://api.openai.com/v1/models", nil, map[string]string{"Authorization": "Bearer " + key})
		return judge(res, []int{200}, regionPhrases)
	}
	out := judge(Get(c, "GET", "https://api.openai.com/v1/models", nil, nil), []int{401}, regionPhrases)
	if out.Status == OK {
		out.Status, out.Detail = Unknown, "set OPENAI_API_KEY for a full check"
	}
	return out
}

func dockerHub(r Route) Result {
	c := r.Client(10 * time.Second)
	// The registry answers 401 to everyone; the sanctions block shows up on the token service.
	reg := judge(Get(c, "GET", "https://registry-1.docker.io/v2/", nil, nil), []int{401, 200}, nil)
	if reg.Status != OK {
		return reg
	}
	tok := judge(Get(c, "GET", "https://auth.docker.io/token?service=registry.docker.io&scope=repository:library/alpine:pull", nil, nil), []int{200}, nil)
	tok.Latency += reg.Latency
	return tok
}

// gemini needs a key for a definitive answer: Google only checks the caller's region on real calls.
func gemini(r Route) Result {
	c := r.Client(15 * time.Second)
	key := os.Getenv("GEMINI_API_KEY")
	if key == "" {
		key = os.Getenv("GOOGLE_API_KEY")
	}
	if key == "" {
		res := Get(c, "GET", "https://generativelanguage.googleapis.com/v1beta/models?key=rahyab-probe", nil, nil)
		out := judge(res, []int{400}, regionPhrases)
		if out.Status == OK {
			out.Status, out.Detail = Unknown, "set GEMINI_API_KEY for a full check"
		}
		return out
	}
	model := "gemini-flash-latest"
	list := Get(c, "GET", "https://generativelanguage.googleapis.com/v1beta/models?pageSize=100&key="+key, nil, nil)
	if list.Err == nil && list.Code == 200 {
		var v struct {
			Models []struct {
				Name    string   `json:"name"`
				Methods []string `json:"supportedGenerationMethods"`
			} `json:"models"`
		}
		if json.Unmarshal([]byte(list.Body), &v) == nil {
			for _, m := range v.Models {
				if strings.Contains(m.Name, "flash") && contains(m.Methods, "generateContent") {
					model = strings.TrimPrefix(m.Name, "models/")
					break
				}
			}
		}
	}
	body := `{"contents":[{"parts":[{"text":"hi"}]}],"generationConfig":{"maxOutputTokens":1}}`
	res := Get(c, "POST", "https://generativelanguage.googleapis.com/v1beta/models/"+model+":generateContent",
		strings.NewReader(body), map[string]string{"Content-Type": "application/json", "x-goog-api-key": key})
	return judge(res, []int{200}, regionPhrases)
}

func contains(xs []string, s string) bool {
	for _, x := range xs {
		if x == s {
			return true
		}
	}
	return false
}
