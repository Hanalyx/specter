// Measured entries for older view fixtures. A covered AC has a passing run;
// an uncovered AC has no result or source annotation in these workspaces.
export function measuredCriteria(
  covered: string[], uncovered: string[], files: string[] | Record<string, string[]>,
) {
  const criteria = [
    ...covered.map(acID => ({
      acID, status: 'covered' as const, resultStatus: 'passed',
      files: Array.isArray(files) ? files : files[acID],
    })),
    ...uncovered.map(acID => ({
      acID, status: 'uncovered' as const, resultStatus: null, files: [] as string[],
    })),
  ];
  return { criteria: criteria.sort((a, b) => a.acID.localeCompare(b.acID)) };
}
