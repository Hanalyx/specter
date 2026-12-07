const typescriptCompilerControl: number = 1;
test("neutral log", () => {
  // @spec transport-spec
  // @ac AC-01
  console.log("// @spec transport-spec");
  console.log("// @ac AC-01");
});
test("neutral info", () => {
  // @spec transport-spec
  // @ac AC-01
  console.info("// @spec transport-spec");
  console.info("// @ac AC-01");
});
test("neutral debug", () => {
  // @spec transport-spec
  // @ac AC-01
  console.debug("// @spec transport-spec");
  console.debug("// @ac AC-01");
});
test("neutral warn", () => {
  // @spec transport-spec
  // @ac AC-01
  console.warn("// @spec transport-spec");
  console.warn("// @ac AC-01");
});
test("neutral error", () => {
  // @spec transport-spec
  // @ac AC-01
  console.error("// @spec transport-spec");
  console.error("// @ac AC-01");
});
test("transport-spec/AC-01 name control", () => {
  // @spec transport-spec
  // @ac AC-01
  console.warn("// @spec other-spec");
  console.error("// @ac AC-02");
});
test("neutral first record", () => {
  // @spec transport-spec
  // @ac AC-01
  console.log("// @spec other-spec");
  console.log("// @spec transport-spec");
  console.log("// @ac AC-02,AC-01;AC-01");
  console.log("// @ac AC-01");
});
test("neutral mixed", () => {
  // @spec transport-spec
  // @ac AC-01
  console.log("// @spec transport-spec");
  console.warn("// @spec other-spec");
  console.error("// @ac AC-02,AC-01;AC-01");
  console.info("// @ac AC-01");
});
describe("neutral parent", () => {
  console.log("// @spec transport-spec");
  test("neutral child", () => {
    // @spec transport-spec
    // @ac AC-01
    console.log("// @ac AC-01");
  });
});
test("neutral sibling spec", () => {
  // @spec transport-spec
  // @ac AC-01
  console.log("// @spec transport-spec");
});
test("neutral sibling ac", () => {
  // @spec transport-spec
  // @ac AC-01
  console.log("// @ac AC-01");
});
describe("transport-spec/AC-01 inherited", () => {
  test("neutral leaf", () => {
    // @spec transport-spec
    // @ac AC-01
  });
});
