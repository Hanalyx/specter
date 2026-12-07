// @spec flow-spec
// @ac AC-01
test("neutral", () => {
  [1].forEach(() => { console.log("// @spec flow-spec\n// @ac AC-01"); });
});
const compilerControl: number = 1;
