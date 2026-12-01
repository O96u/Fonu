package nativegateway

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/fonu/fonu/internal/proxy"
)

// Accept a deliberately bounded subset of request-only SecRule syntax.
// Rebuild directives from validated fields instead of executing arbitrary .conf
// configuration (Include, external operators, ctl, allow, logging, etc.).
var customLine = regexp.MustCompile("^SecRule[ \t]+([^ \t]+)[ \t]+\"([^\"\r\n]+)\"[ \t]+\"([^\"\r\n]+)\"$")
var customVariable = regexp.MustCompile("^(REQUEST_URI|REQUEST_URI_RAW|REQUEST_FILENAME|REQUEST_METHOD|REQUEST_HEADERS_NAMES|REQUEST_HEADERS(:[A-Za-z0-9_-]+)?|ARGS_NAMES|ARGS(:[A-Za-z0-9_.-]+)?|REQUEST_BODY|QUERY_STRING|REMOTE_ADDR)$")
var customName = regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9_.-]{0,94}\\.[cC][oO][nN][fF]$")
var customMessage = regexp.MustCompile("^msg:'[^'\"\\\\,%{}\\r\\n]{1,120}'$")
var customOperators = map[string]bool{"@rx":true,"@streq":true,"@contains":true,"@beginsWith":true,"@endsWith":true,"@eq":true,"@gt":true,"@ge":true,"@lt":true,"@le":true}
var customTransforms = map[string]bool{"t:none":true,"t:lowercase":true,"t:urlDecodeUni":true,"t:htmlEntityDecode":true,"t:compressWhitespace":true}

func customProfileDirectives(p proxy.WAFProfile, catalog []RuleFile, includeDisabled bool) (string,error) {
	names:=map[string]bool{}
	for _,f:=range catalog {names[strings.ToLower(f.Name)]=true}
	ids:=map[int]bool{}
	var out strings.Builder
	rules:=0
	for _,file:=range p.CustomRules {
		key:=strings.ToLower(file.Name)
		if !customName.MatchString(file.Name)||names[key] {return "",fmt.Errorf("自定义规则文件名无效或重复：%s",file.Name)}
		names[key]=true
		if !utf8.ValidString(file.Content) {return "",fmt.Errorf("自定义规则必须是 UTF-8 文本")}
		content:=strings.TrimPrefix(file.Content,"\uFEFF")
		content=strings.ReplaceAll(content,"\r\n","\n")
		count:=0
		for i,line:=range strings.Split(content,"\n") {
			line=strings.TrimSpace(line)
			if line==""||strings.HasPrefix(line,"#"){continue}
			fail:=func(reason string)(string,error){return "",fmt.Errorf("%s 第 %d 行：%s",file.Name,i+1,reason)}
			m:=customLine.FindStringSubmatch(line)
			if len(m)!=4||len(line)>2048||strings.ContainsAny(line,"\x00\r")||strings.Contains(line,"%{") {return fail("仅支持单行请求 SecRule，操作符和动作需使用双引号")}
			for _,c:=range line {if c<32&&c!='\t'||c==127{return fail("包含非法控制字符")}}
			for _,v:=range strings.Split(m[1],"|"){if !customVariable.MatchString(v){return fail("不支持该检测变量")}}
			op,arg,ok:=strings.Cut(m[2]," ")
			if !ok||!customOperators[op]||strings.TrimSpace(arg)==""||len(arg)>1024||strings.HasSuffix(arg,"\\"){return fail("不支持该操作符或参数")}
			if op=="@rx"{if _,err:=regexp.Compile(arg);err!=nil{return fail("正则表达式无效")}}
			id,phase:=0,0
			action,msg:="",""
			transforms:=[]string{}
			for _,part:=range strings.Split(m[3],","){
				a:=strings.TrimSpace(part)
				switch {
				case strings.HasPrefix(a,"id:"):
					n,err:=strconv.Atoi(strings.TrimPrefix(a,"id:"));if err!=nil||n<100000||n>199999||id!=0||ids[n]{return fail("规则 ID 必须唯一且在 100000–199999 范围内")};id=n
				case a=="phase:1"||a=="phase:2":
					if phase!=0{return fail("phase 重复")};phase=int(a[len(a)-1]-'0')
				case a=="deny"||a=="pass":
					if action!=""{return fail("仅允许一个 deny 或 pass 动作")};action=a
				case a=="log"||a=="status:403":
					// Logging and rejection status are normalized below.
				case customMessage.MatchString(a):
					if msg!=""{return fail("msg 重复")};msg=a
				case customTransforms[a]:
					if len(transforms)>=4{return fail("转换动作最多四个")};transforms=append(transforms,a)
				default:return fail("不支持的动作；禁止修改引擎、规则及外部资源")
				}
			}
			if id==0||phase==0||action==""||msg==""{return fail("必须提供 id、phase:1/2、deny/pass 和 msg")}
			ids[id]=true;count++;rules++
			if rules>64{return fail("每个规则组最多 64 条自定义规则")}
			if file.Enabled||includeDisabled{
				actions:=[]string{fmt.Sprintf("id:%d",id),fmt.Sprintf("phase:%d",phase),action,"log",msg}
				if action=="deny"{actions=append(actions,"status:403")}
				actions=append(actions,"t:none")
				actions=append(actions,transforms...)
				fmt.Fprintf(&out,"SecRule %s \"%s\" \"%s\"\n",m[1],m[2],strings.Join(actions,","))
			}
		}
		if count==0{return "",fmt.Errorf("%s 没有有效自定义规则",file.Name)}
	}
	return out.String(),nil
}
