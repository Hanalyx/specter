// @spec flow-spec
// @ac AC-01
test("flow-spec/AC-01", () => {
  [1].forEach(() => { console.log("// @spec flow-spec\n// @ac AC-01"); });
});
const compilerControl: number = 1;
