// Which release is running, and which is the latest.
//
// Every push to `main` is deployed (see .github/workflows/deploy-cloud-run.yml),
// so the latest release is the latest commit on `main`. The commit a build was
// made from is how to tell whether it is that one.

/** The GitHub repository whose `main` branch is the latest release. */
export const REPOSITORY = "sfines/gf_wish_list";

export interface BuildInfo {
  version: string;
  /** Absent in development builds, which are not made from a deploy. */
  commit?: string;
}

/** The release this front-end was built as. */
export const APP_BUILD: BuildInfo = {
  version: __APP_VERSION__,
  commit: import.meta.env.VITE_APP_COMMIT || undefined,
};

export const shortCommit = (commit: string) => commit.slice(0, 7);

/**
 * Whether two commit ids name the same commit. A full id and its abbreviation
 * are the same commit; anything shorter than seven characters is too ambiguous
 * to match.
 */
export function sameCommit(a: string, b: string): boolean {
  const x = a.trim().toLowerCase();
  const y = b.trim().toLowerCase();
  if (x.length < 7 || y.length < 7) return false;
  return x.startsWith(y) || y.startsWith(x);
}

/**
 * The latest commit on `main`, read from GitHub's public API. The request has
 * only a CORS-safelisted header, so the browser sends no preflight, and nothing
 * identifying the user is sent. GitHub allows 60 such requests an hour per
 * address, which is why this runs only when someone opens the version panel.
 */
export async function getLatestCommit(signal?: AbortSignal): Promise<string> {
  const response = await fetch(
    `https://api.github.com/repos/${REPOSITORY}/commits/main`,
    { headers: { Accept: "application/vnd.github.sha" }, signal }
  );
  if (!response.ok) {
    throw new Error(`GitHub answered ${response.status}`);
  }
  const sha = (await response.text()).trim();
  if (!/^[0-9a-f]{40}$/i.test(sha)) {
    throw new Error("GitHub did not return a commit id");
  }
  return sha;
}
