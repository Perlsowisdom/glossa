package plugin

import (
	"testing"

	"github.com/dop251/goja"
)

func TestProbe(t *testing.T) {
	vm := goja.New()
	prom, resolve, _ := vm.NewPromise()
	vm.Set("p", prom)
	vm.Set("log", func(s string) { t.Log("log:", s) })
	_, err := vm.RunString(`
	  class A { #x = 1; get x() { return this.#x } static s = 2 }
	  const f = async (a, ...r) => { const v = await p; log("got " + v + " " + new A().x + " " + (r?.length ?? 0) + " " + (a ?? "n")); return {...{a:1}, b: [1,2].includes(2)} };
	  f(1).then(v => log(JSON.stringify(v)));
	`)
	t.Log("err1", err)
	_, err = vm.RunString(`(async()=>{ for await (const q of [1]) { log("fa"+q) } ; log(String(2**3)); log("x".padStart(3,"-")); log(Object.entries({a:1}).join()); log(typeof globalThis.BigInt + typeof Symbol.asyncIterator + typeof Promise.allSettled + typeof Object.fromEntries + typeof String.prototype.replaceAll + typeof Array.prototype.at+ typeof structuredClone + typeof TextEncoder + typeof URL) })()`)
	t.Log("err2", err)
	resolve("V")
	_, err = vm.RunString(`1`)
	t.Log("after", err)
}
