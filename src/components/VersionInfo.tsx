import { useEffect, useState } from "react";
import { Info } from "lucide-react";
import { Popover, PopoverContent, PopoverTrigger } from "./ui/popover";
import { getApiVersion } from "../utils/api";
import {
  APP_BUILD,
  getLatestCommit,
  sameCommit,
  shortCommit,
} from "../utils/release";

type Check<T> =
  | { state: "loading" }
  | { state: "ok"; value: T }
  | { state: "error" };

type Build = { version: string; commit?: string };
type Standing = "latest" | "behind" | "unknown";

// The API reports "dev" / "unknown" when it was not built by a deploy.
const apiBuild = (r: { version: string; commit: string }): Build => ({
  version: r.version,
  commit: r.commit === "unknown" ? undefined : r.commit,
});

function standing(build: Build | undefined, latest: string | undefined): Standing {
  if (!build?.commit || !latest) return "unknown";
  return sameCommit(build.commit, latest) ? "latest" : "behind";
}

function Row({
  label,
  check,
  latest,
}: {
  label: string;
  check: Check<Build>;
  latest: string | undefined;
}) {
  let detail: React.ReactNode;
  if (check.state === "loading") {
    detail = <span className="text-muted-foreground">Checking…</span>;
  } else if (check.state === "error") {
    detail = <span className="text-muted-foreground">Unavailable</span>;
  } else {
    const { version, commit } = check.value;
    const s = standing(check.value, latest);
    // A build with no commit did not come from a deploy. An unstamped API calls
    // itself "dev", which says no more than that.
    const parts: React.ReactNode[] = [];
    if (version !== "dev") parts.push(<span key="v">{`v${version}`}</span>);
    parts.push(
      commit ? (
        <code key="c" className="text-xs">
          {shortCommit(commit)}
        </code>
      ) : (
        <span key="d">dev build</span>
      )
    );
    detail = (
      <>
        {parts.flatMap((part, i) =>
          i === 0 ? [part] : [<span key={`s${i}`} aria-hidden="true"> · </span>, part]
        )}
        {s === "latest" && <span className="ml-2 text-green-700">Latest</span>}
        {s === "behind" && (
          <span className="ml-2 text-amber-700">Not the latest</span>
        )}
      </>
    );
  }
  return (
    <div className="flex items-baseline justify-between gap-4">
      <dt className="text-muted-foreground">{label}</dt>
      <dd className="text-right">{detail}</dd>
    </div>
  );
}

/**
 * A small icon in the corner of every screen. Opening it shows the version and
 * commit of the front-end and of the API, and whether they are the latest
 * release (the latest commit on `main`, which is what gets deployed).
 */
export function VersionInfo() {
  const [open, setOpen] = useState(false);
  const [api, setApi] = useState<Check<Build>>({ state: "loading" });
  const [latest, setLatest] = useState<Check<string>>({ state: "loading" });

  // Look again every time it is opened, so a release made since is never missed.
  useEffect(() => {
    if (!open) return;
    let cancelled = false;
    const controller = new AbortController();
    setApi({ state: "loading" });
    setLatest({ state: "loading" });
    getApiVersion().then(
      (r) => !cancelled && setApi({ state: "ok", value: apiBuild(r) }),
      () => !cancelled && setApi({ state: "error" })
    );
    getLatestCommit(controller.signal).then(
      (sha) => !cancelled && setLatest({ state: "ok", value: sha }),
      () => !cancelled && setLatest({ state: "error" })
    );
    return () => {
      cancelled = true;
      controller.abort();
    };
  }, [open]);

  const latestSha = latest.state === "ok" ? latest.value : undefined;
  const appStanding = standing(APP_BUILD, latestSha);
  const apiStanding = api.state === "ok" ? standing(api.value, latestSha) : "unknown";

  let summary: string | null = null;
  if (latest.state === "error") {
    summary = "Couldn't check for the latest release.";
  } else if (api.state === "error") {
    summary = "Couldn't reach the API, so the release can't be fully checked.";
  } else if (latest.state === "ok" && api.state !== "loading") {
    if (appStanding === "behind" || apiStanding === "behind") {
      summary =
        "A newer release is available." +
        (appStanding === "behind" ? " Reload the page to get it." : "");
    } else if (appStanding === "latest" && apiStanding === "latest") {
      summary = "You have the latest release.";
    } else if (!APP_BUILD.commit) {
      summary = "This is a development build, so it isn't compared with the latest release.";
    } else {
      summary = "Can't tell whether you have the latest release.";
    }
  }

  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger asChild>
        <button
          type="button"
          aria-label="Version information"
          className="fixed bottom-3 right-3 z-40 flex size-8 items-center justify-center rounded-full text-muted-foreground opacity-40 transition-opacity hover:opacity-100 focus-visible:opacity-100 data-[state=open]:opacity-100"
        >
          <Info className="size-4" aria-hidden="true" />
        </button>
      </PopoverTrigger>
      <PopoverContent side="top" align="end" className="w-80 text-sm">
        <h2 className="mb-3 font-medium">Version</h2>
        <dl className="space-y-1">
          <Row label="App" check={{ state: "ok", value: APP_BUILD }} latest={latestSha} />
          <Row label="API" check={api} latest={latestSha} />
        </dl>
        <p className="mt-3 text-muted-foreground" role="status">
          {summary ?? "Checking for the latest release…"}
        </p>
        {latestSha && (
          <p className="mt-1 text-xs text-muted-foreground">
            Latest: <code>{shortCommit(latestSha)}</code>
          </p>
        )}
      </PopoverContent>
    </Popover>
  );
}
