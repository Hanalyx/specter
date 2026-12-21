// @spec spec-ingest
package ingest

import "testing"

// @ac AC-59
func TestJestMixedSuite(t *testing.T) {
	t.Run("spec-ingest/AC-59/focused", func(t *testing.T) {
		// Jest 30.5.2 emits focused for a mix of passing and pending tests.
		file, err := ReadJestCases([]byte(`{"success":true,"wasInterrupted":false,"numRuntimeErrorTestSuites":0,
 "numFailedTestSuites":0,"numTotalTestSuites":1,"numPassedTestSuites":1,"numTotalTests":2,"numFailedTests":0,
 "numPassedTests":1,"numPendingTests":1,"testResults":[{"status":"focused","assertionResults":[
 {"ancestorTitles":[],"title":"demo/AC-01","fullName":"demo/AC-01","status":"passed"},
 {"ancestorTitles":[],"title":"demo/AC-02","fullName":"demo/AC-02","status":"pending"}]}]}`))
		if err != nil || len(file.Results) != 2 || file.Results[0].Status != StatusPassed || file.Results[1].Status != StatusSkipped {
			t.Fatalf("%+v, %v", file, err)
		}
	})
}
