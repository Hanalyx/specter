// @spec spec-vscode

import { extractAnnotationEvidence } from './annotations';
import type { ParseResult } from './client';
import type {
  AnnotationEvidence,
  CoverageReport,
  SpecCoverageEntry,
  SpecEntry,
  SpecIndex,
} from './types';

// ---------------------------------------------------------------------------
// C-37: one spec index per workspace folder, built from the spec files a
// completed coverage measurement lists
// C-38: the peer evidence of the same measurement, published with that index
// ---------------------------------------------------------------------------

/**
 * The members of the `parse --json` document's `value` that the index reads.
 * The keys are the spec schema's own. A document without errors always
 * carries `status` and `tier`. Go writes a nil slice as `null` and drops an
 * `omitempty` field, so every list may be null or absent.
 */
interface ParsedSpec {
  status: string;
  tier: number;
  constraints?: Array<{ id: string; description: string }> | null;
  acceptance_criteria?: Array<{
    id: string;
    description: string;
    references_constraints?: string[] | null;
  }> | null;
}

/** The one client call a build makes. SpecterClient satisfies it. */
export interface SpecFileReader {
  parse(filePath: string): Promise<ParseResult>;
}

/** Reads one test file as text. It rejects when the file cannot be read. */
export type TestFileReader = (filePath: string) => Promise<string>;

/**
 * What a folder knows about which test file references which spec and
 * criterion (C-38): the measured report whose listed test files were read,
 * and what each of them held at that time. The candidate files and their
 * references are one published unit, so `report` is the report of this
 * evidence and can be older than the folder's current one.
 */
export interface PeerEvidence {
  report: CoverageReport | null;
  records: AnnotationEvidence[];
}

interface FolderState {
  index: SpecIndex;
  peers: PeerEvidence;
  /** Number of the newest build started for this folder. */
  latestBuild: number;
}

/**
 * Index keys are own properties (C-37). A null prototype means a lookup of
 * `constructor` or `toString` finds a spec or nothing, never a member of
 * Object.prototype.
 */
function emptyIndex(): SpecIndex {
  return { specs: Object.create(null) as SpecIndex['specs'] };
}

function noPeers(): PeerEvidence {
  return { report: null, records: [] };
}

/**
 * The index entry for one parsed spec file. Verdict fields are copied from
 * the coverage entry and never computed from the file (C-37).
 */
function specEntryFrom(entry: SpecCoverageEntry, file: string, spec: ParsedSpec): SpecEntry {
  const acs = spec.acceptance_criteria ?? [];
  const constraints = (spec.constraints ?? []).map(c => ({ id: c.id, description: c.description }));
  const constraintReferences: Record<string, string[]> = {};
  for (const constraint of constraints) {
    constraintReferences[constraint.id] = acs
      .filter(ac => (ac.references_constraints ?? []).includes(constraint.id))
      .map(ac => ac.id);
  }
  return {
    id: entry.specID,
    title: entry.specID,
    tier: spec.tier,
    file,
    acs: acs.map(ac => ({ id: ac.id, description: ac.description })),
    constraints,
    constraintReferences,
    coveragePct: entry.coveragePct,
    status: spec.status,
  };
}

/**
 * Read one spec file through `parse --json`. A call that rejects and a
 * document that reports an error both yield no entry, and neither stops the
 * build: the other specs of the report are still indexed (C-37).
 */
async function readSpec(
  entry: SpecCoverageEntry,
  file: string,
  reader: SpecFileReader,
): Promise<SpecEntry | undefined> {
  let result: ParseResult;
  try {
    result = await reader.parse(file);
  } catch {
    return undefined;
  }
  if (result.ok === false || result.errors.length > 0) return undefined;
  if (result.value === null || typeof result.value !== 'object') return undefined;
  return specEntryFrom(entry, file, result.value as ParsedSpec);
}

/**
 * What one listed test file references. A file that cannot be read holds no
 * verified reference, so it yields no record and is never cited (C-38).
 */
async function readEvidence(file: string, read: TestFileReader): Promise<AnnotationEvidence[]> {
  try {
    return extractAnnotationEvidence(await read(file), file);
  } catch {
    return [];
  }
}

/**
 * The spec indexes and the peer evidence of the activated workspace folders,
 * keyed like the per-folder clients.
 */
export class SpecIndexStore {
  private readonly folders = new Map<string, FolderState>();

  /**
   * A folder was activated. It answers from an empty index and with no peer
   * evidence until its first build is published. A folder removed and added
   * again at the same path gets a new state object, which is how a build of
   * the removed one is told apart from it.
   */
  open(key: string): void {
    this.folders.set(key, { index: emptyIndex(), peers: noPeers(), latestBuild: 0 });
  }

  /**
   * A folder was removed: its index and its peer evidence are discarded and
   * its builds go stale.
   */
  close(key: string): void {
    this.folders.delete(key);
  }

  /** Deactivation: every index is discarded and every build goes stale. */
  clear(): void {
    this.folders.clear();
  }

  /**
   * The index of one folder. A key that names no activated folder, and no
   * key at all, get an empty index, so a document no folder owns is answered
   * with content from no folder.
   */
  get(key: string | undefined): SpecIndex {
    return (key !== undefined ? this.folders.get(key)?.index : undefined) ?? emptyIndex();
  }

  /**
   * The peer evidence last published for one folder. A key that names no
   * activated folder, and no key at all, get none.
   */
  peers(key: string | undefined): PeerEvidence {
    return (key !== undefined ? this.folders.get(key)?.peers : undefined) ?? noPeers();
  }

  /**
   * Build a folder's index and peer evidence from a completed coverage
   * report and publish both in one step. `report` carries absolute paths: the
   * report store resolves them against the CLI's directory when it takes a
   * report in (AC-33).
   *
   * The listed test files are read first, as they stand when the measurement
   * is taken in, then the spec files, one at a time. The build checks before
   * each read and before publishing that it is still the newest build of a
   * folder that is still open. A build that is not stops there, so it starts
   * no further CLI call and writes nothing. Until it publishes, the folder's
   * previous index and evidence stay in use, whole.
   */
  async rebuild(
    key: string,
    report: CoverageReport,
    reader: SpecFileReader,
    readTestFile: TestFileReader,
  ): Promise<void> {
    const folder = this.folders.get(key);
    if (!folder) return;
    const build = ++folder.latestBuild;
    const isCurrent = (): boolean =>
      this.folders.get(key) === folder && folder.latestBuild === build;
    const entries = report.entries ?? [];

    const records: AnnotationEvidence[] = [];
    for (const file of new Set(entries.flatMap(entry => entry.testFiles ?? []))) {
      if (!isCurrent()) return;
      records.push(...(await readEvidence(file, readTestFile)));
    }

    const next = emptyIndex();
    for (const entry of entries) {
      if (!entry.specFile) continue;
      if (!isCurrent()) return;
      const spec = await readSpec(entry, entry.specFile, reader);
      if (spec) next.specs[entry.specID] = spec;
    }
    if (!isCurrent()) return;
    folder.index = next;
    folder.peers = { report, records };
  }
}
