package syntax

// The languages, by the editor's language ids (editview's lang.go).

func dq() quote  { return quote{open: `"`, close: `"`, esc: true} }
func sq() quote  { return quote{open: "'", close: "'", esc: true} }
func chr() quote { return quote{open: "'", close: "'", esc: true, short: true} }

// The words many languages share.
const (
	cKeywords = "k if else for while do switch case default break continue return goto"
	jsWords   = cKeywords + " throw try catch finally new delete typeof instanceof in of void yield await async with debugger" +
		"; s function class const let var import export from as extends implements interface type enum namespace declare abstract public private protected readonly static get set keyof infer satisfies" +
		"; t string number boolean any unknown never object symbol bigint" +
		"; c true false null undefined NaN Infinity this super" +
		"; b console require module exports document window globalThis process"
)

var langs = map[string]*Lang{
	"go": newLang(&spec{
		line: []string{"//"}, block: [][2]string{{"/*", "*/"}},
		quotes: []quote{{open: "`", close: "`", multi: true}, dq(), chr()},
		words: "k break case continue default defer else fallthrough for go goto if range return select switch" +
			"; s chan const func import interface map package struct type var" +
			"; t bool byte complex64 complex128 error float32 float64 int int8 int16 int32 int64 rune string uint uint8 uint16 uint32 uint64 uintptr any comparable" +
			"; c true false nil iota" +
			"; b append cap clear close complex copy delete imag len make max min new panic print println real recover",
		funcs: true,
	}),
	"gomod": newLang(&spec{
		line: []string{"//"}, quotes: []quote{dq()},
		words: "s module go require replace exclude retract toolchain godebug tool",
	}),
	"python": newLang(&spec{
		line:   []string{"#"},
		quotes: []quote{{open: `"""`, close: `"""`, multi: true, esc: true}, {open: "'''", close: "'''", multi: true, esc: true}, dq(), sq()},
		words: "k if elif else for while break continue return try except finally raise with as pass yield await async in is not and or lambda assert del global nonlocal match case" +
			"; s def class import from" +
			"; t int float str bool bytes list dict set tuple object type complex" +
			"; c True False None self cls" +
			"; b print len range open isinstance super enumerate zip map filter sorted min max sum any all abs input repr iter next property staticmethod classmethod getattr setattr hasattr",
		funcs: true, capType: true, at: true,
	}),
	"javascript":      jsLike(),
	"javascriptreact": jsLike(),
	"typescript":      jsLike(),
	"typescriptreact": jsLike(),
	"json": newLang(&spec{
		quotes: []quote{dq()}, words: "c true false null", keys: true,
	}),
	"jsonc": newLang(&spec{
		line: []string{"//"}, block: [][2]string{{"/*", "*/"}},
		quotes: []quote{dq()}, words: "c true false null", keys: true,
	}),
	"rust": newLang(&spec{
		line: []string{"//"}, block: [][2]string{{"/*", "*/"}},
		quotes: []quote{{open: `"`, close: `"`, esc: true, multi: true}, chr()},
		words: "k if else match for while loop break continue return in as move ref mut unsafe async await dyn where" +
			"; s fn let const static struct enum trait impl type mod use pub crate extern union" +
			"; t i8 i16 i32 i64 i128 isize u8 u16 u32 u64 u128 usize f32 f64 bool char str String Vec Option Result Box Self" +
			"; c true false None Some Ok Err self super",
		funcs: true, capType: true, bang: true,
	}),
	"c":      cLike(false),
	"cpp":    cLike(true),
	"csharp": javaLike("; s using namespace class struct interface enum record delegate event public private protected internal static readonly const sealed abstract virtual override async partial var new; t int long short byte bool char string object decimal double float uint ulong void dynamic; c true false null this base", true),
	"java":   javaLike("; s package import class interface enum record extends implements public private protected static final abstract native synchronized transient volatile var new; t int long short byte boolean char double float void String Object; c true false null this super", false),
	"kotlin": javaLike("; s package import class interface object fun val var typealias data sealed open override abstract private public protected internal companion inline suspend enum when; t Int Long Short Byte Boolean Char Double Float String Unit Any Nothing; c true false null this super it", false),
	"swift":  javaLike("; s import class struct enum protocol extension func let var init deinit typealias public private fileprivate internal open static override mutating guard defer where; t Int Double Float Bool String Character Void Any; c true false nil self Self super", false),
	"scala":  javaLike("; s package import class object trait def val var extends with type case sealed implicit lazy override private protected new; t Int Long Double Float Boolean Char String Unit Any Nothing; c true false null this super", false),
	"dart":   javaLike("; s import export library part class mixin extends implements with enum typedef var final const late static abstract async await required factory; t int double num bool String void dynamic List Map Set Future Stream; c true false null this super", false),
	"proto": newLang(&spec{
		line: []string{"//"}, block: [][2]string{{"/*", "*/"}}, quotes: []quote{dq(), sq()},
		words: "s syntax edition package import option message enum service rpc returns repeated optional required oneof map reserved extend stream" +
			"; t int32 int64 uint32 uint64 sint32 sint64 fixed32 fixed64 sfixed32 sfixed64 bool string bytes double float" +
			"; c true false",
		capType: true,
	}),
	"php": newLang(&spec{
		line: []string{"//", "#"}, block: [][2]string{{"/*", "*/"}}, quotes: []quote{dq(), sq()},
		words: cKeywords + " throw try catch finally foreach as new instanceof echo print yield match" +
			"; s function class interface trait enum namespace use extends implements public private protected static final abstract const var fn" +
			"; t int float string bool array object callable iterable void mixed" +
			"; c true false null TRUE FALSE NULL" +
			"; b isset unset empty array count strlen",
		funcs: true, capType: true, dollar: true,
	}),
	"ruby": newLang(&spec{
		line: []string{"#"}, quotes: []quote{dq(), sq(), {open: "`", close: "`", esc: true}},
		words: "k if elsif else unless case when while until for in do begin rescue ensure retry return break next redo yield then and or not end" +
			"; s def class module require require_relative include extend attr_accessor attr_reader attr_writer alias" +
			"; c true false nil self super" +
			"; b puts print p raise lambda proc",
		capType: true,
	}),
	"lua": newLang(&spec{
		line: []string{"--"}, block: [][2]string{{"--[[", "]]"}},
		quotes: []quote{{open: "[[", close: "]]", multi: true}, dq(), sq()},
		words: "k if then elseif else end for while repeat until do break return goto in and or not" +
			"; s function local" +
			"; c true false nil self" +
			"; b print pairs ipairs require type tostring tonumber setmetatable getmetatable error pcall",
		funcs: true,
	}),
	"perl": newLang(&spec{
		line: []string{"#"}, quotes: []quote{dq(), sq()},
		words: "k if elsif else unless while until for foreach last next redo return" +
			"; s sub my our local use package require" +
			"; b print printf die warn",
		funcs: true, dollar: true,
	}),
	"r": newLang(&spec{
		line: []string{"#"}, quotes: []quote{dq(), sq()},
		words: "k if else for while repeat break next return in function" +
			"; c TRUE FALSE NULL NA Inf NaN" +
			"; b library require print cat c list",
		funcs: true,
	}),
	"sql": newLang(&spec{
		line: []string{"--"}, block: [][2]string{{"/*", "*/"}}, quotes: []quote{sq(), dq()},
		words: "k select from where and or not in is like between join inner left right outer full cross on group by order having limit offset union all distinct as case when then else end exists insert into values update set delete returning with recursive" +
			"; s create alter drop table view index database schema primary key foreign references constraint unique default trigger function procedure begin commit rollback transaction grant revoke" +
			"; t int integer bigint smallint serial bigserial decimal numeric real float double varchar char text boolean bool date time timestamp timestamptz interval json jsonb uuid bytea blob" +
			"; c null true false" +
			"; b count sum avg min max coalesce now",
		fold: true, funcs: true,
	}),
	"shellscript": shellLike(),
	"powershell": newLang(&spec{
		line: []string{"#"}, block: [][2]string{{"<#", "#>"}}, quotes: []quote{dq(), {open: "'", close: "'"}},
		words: "k if elseif else switch foreach for while do until break continue return throw try catch finally trap in" +
			"; s function filter param begin process end class enum using",
		fold: true, dollar: true, ident: "-",
	}),
	"bat": newLang(&spec{
		quotes: []quote{{open: `"`, close: `"`}},
		words: "k if else for in do goto call exit not exist defined errorlevel equ neq lss leq gtr geq" +
			"; s set setlocal endlocal echo pushd popd shift",
		fold: true,
	}),
	"css": newLang(&spec{
		block: [][2]string{{"/*", "*/"}}, quotes: []quote{dq(), sq()},
		words: "c important inherit initial unset none auto", ident: "-",
	}),
	"scss": newLang(&spec{
		line: []string{"//"}, block: [][2]string{{"/*", "*/"}}, quotes: []quote{dq(), sq()},
		words: "c important inherit initial unset none auto", ident: "-", dollar: true,
	}),
	"makefile": newLang(&spec{
		line: []string{"#"}, quotes: []quote{dq(), {open: "'", close: "'"}},
		words:  "k ifeq ifneq ifdef ifndef else endif include override export unexport define endef vpath",
		dollar: true, lead: true,
	}),
	"dockerfile": newLang(&spec{
		line: []string{"#"}, quotes: []quote{dq(), {open: "'", close: "'"}},
		words: "k from run cmd label maintainer expose env add copy entrypoint volume user workdir arg onbuild stopsignal healthcheck shell as",
		fold:  true, dollar: true, lead: true, hashCmt: true,
	}),
	"terraform": newLang(&spec{
		line: []string{"#", "//"}, block: [][2]string{{"/*", "*/"}}, quotes: []quote{dq()},
		words: "s resource data variable output module provider locals terraform backend required_providers" +
			"; k for_each count depends_on lifecycle dynamic for in if" +
			"; c true false null",
		funcs: true,
	}),
}

func init() {
	// The languages that are no C, and those built on another.
	langs["markdown"] = &Lang{line: markdown}
	langs["html"] = &Lang{line: markup}
	langs["xml"] = &Lang{line: markup}
	langs["yaml"] = &Lang{line: yaml}
	langs["toml"] = &Lang{line: ini}
	langs["ini"] = &Lang{line: ini}
	langs["dotenv"] = &Lang{line: ini}
	langs["diff"] = &Lang{line: diff}
	langs["ignore"] = &Lang{line: ignore}
	langs["bat"].line = batch
	langs["makefile"].line = makefile
	langs["css"].line = css
	langs["scss"].line = css
}

// jsLike is JavaScript or TypeScript, JSX included as code.
func jsLike() *Lang {
	return newLang(&spec{
		line: []string{"//"}, block: [][2]string{{"/*", "*/"}},
		quotes: []quote{{open: "`", close: "`", multi: true, esc: true}, dq(), sq()},
		words:  jsWords, funcs: true, capType: true, at: true, ident: "$",
	})
}

// cLike is C, or C++ with its own words.
func cLike(plus bool) *Lang {
	words := cKeywords + " sizeof typedef" +
		"; s struct union enum const static extern volatile register inline auto" +
		"; t void char short int long float double signed unsigned bool size_t ssize_t int8_t int16_t int32_t int64_t uint8_t uint16_t uint32_t uint64_t uintptr_t wchar_t FILE" +
		"; c true false NULL"
	if plus {
		words += " nullptr this; k try catch throw new delete template typename using namespace operator co_await co_return co_yield" +
			"; s class public private protected virtual override final friend constexpr consteval noexcept explicit mutable static_assert" +
			"; t string vector map set unique_ptr shared_ptr optional auto"
	}
	return newLang(&spec{
		line: []string{"//"}, block: [][2]string{{"/*", "*/"}}, quotes: []quote{dq(), chr()},
		words: words, funcs: true, hash: true,
	})
}

// javaLike is a language of the C family with classes; words adds its own
// to the shared control words.
func javaLike(words string, hash bool) *Lang {
	return newLang(&spec{
		line: []string{"//"}, block: [][2]string{{"/*", "*/"}},
		quotes: []quote{{open: `"""`, close: `"""`, multi: true, esc: true}, dq(), chr()},
		words:  cKeywords + " throw throws try catch finally instanceof is in when" + words,
		funcs:  true, capType: true, at: true, hash: hash,
	})
}

// shellLike is sh, bash and zsh.
func shellLike() *Lang {
	return newLang(&spec{
		line: []string{"#"}, quotes: []quote{{open: `"`, close: `"`, esc: true, multi: true}, {open: "'", close: "'", multi: true}, {open: "`", close: "`", esc: true}},
		words: "k if then else elif fi for while until do done case esac in function return break continue exit select time" +
			"; s export local declare readonly typeset unset alias source" +
			"; b echo printf read cd pwd test eval exec trap shift set wait kill",
		dollar: true, hashCmt: true,
	})
}
