import { render, screen, fireEvent, waitFor, within } from "@testing-library/react";
import { vi, describe, it, expect, beforeEach } from "vitest";
import { VersionInfo } from "./VersionInfo";
import * as api from "../utils/api";
import * as release from "../utils/release";

const { appBuild } = vi.hoisted(() => ({
  appBuild: { version: "0.2.0", commit: undefined as string | undefined },
}));

vi.mock("../utils/api", () => ({ getApiVersion: vi.fn() }));
vi.mock("../utils/release", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../utils/release")>()),
  APP_BUILD: appBuild,
  getLatestCommit: vi.fn(),
}));

const NEW = "490f9d7e979be3cccdb4b6bf9e713be4d06818cb";
const OLD = "936b88bbe5ab0f05bf2feef0a897bf1da48461b8";

const apiVersion = (version: string, commit: string) =>
  vi.mocked(api.getApiVersion).mockResolvedValue({ version, commit });
const latest = (sha: string) =>
  vi.mocked(release.getLatestCommit).mockResolvedValue(sha);

const openIt = () =>
  fireEvent.click(screen.getByRole("button", { name: /version information/i }));
const row = (label: string) =>
  screen.getByText(label, { selector: "dt" }).closest("div")!;

describe("the version icon", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    appBuild.version = "0.2.0";
    appBuild.commit = NEW;
  });

  it("is a small button, and shows nothing until it is clicked", () => {
    render(<VersionInfo />);
    expect(
      screen.getByRole("button", { name: /version information/i })
    ).toBeInTheDocument();
    expect(screen.queryByText(/0\.2\.0/)).not.toBeInTheDocument();
    expect(api.getApiVersion).not.toHaveBeenCalled();
    expect(release.getLatestCommit).not.toHaveBeenCalled();
  });

  it("says you have the latest release when both match the latest commit", async () => {
    apiVersion("0.2.0", NEW);
    latest(NEW);
    render(<VersionInfo />);
    openIt();

    expect(await screen.findByText(/you have the latest release/i)).toBeInTheDocument();
    expect(within(row("App")).getByText("v0.2.0")).toBeInTheDocument();
    expect(within(row("App")).getByText("490f9d7")).toBeInTheDocument();
    expect(within(row("API")).getByText("v0.2.0")).toBeInTheDocument();
    expect(within(row("API")).getByText("490f9d7")).toBeInTheDocument();
  });

  it("says a newer release exists, and to reload, when the app is behind", async () => {
    appBuild.commit = OLD;
    apiVersion("0.2.0", NEW);
    latest(NEW);
    render(<VersionInfo />);
    openIt();

    expect(await screen.findByText(/newer release is available/i)).toBeInTheDocument();
    expect(screen.getByText(/reload the page/i)).toBeInTheDocument();
    expect(within(row("App")).getByText("936b88b")).toBeInTheDocument();
    expect(within(row("App")).getByText(/not the latest/i)).toBeInTheDocument();
    expect(within(row("API")).getByText(/latest/i)).toBeInTheDocument();
  });

  it("says a newer release exists, without asking for a reload, when only the API is behind", async () => {
    apiVersion("0.2.0", OLD);
    latest(NEW);
    render(<VersionInfo />);
    openIt();

    expect(await screen.findByText(/newer release is available/i)).toBeInTheDocument();
    expect(screen.queryByText(/reload the page/i)).not.toBeInTheDocument();
    expect(within(row("API")).getByText(/not the latest/i)).toBeInTheDocument();
  });

  it("still shows both versions when the latest release cannot be checked", async () => {
    apiVersion("0.2.0", NEW);
    vi.mocked(release.getLatestCommit).mockRejectedValue(new Error("rate limited"));
    render(<VersionInfo />);
    openIt();

    expect(
      await screen.findByText(/couldn.t check for the latest release/i)
    ).toBeInTheDocument();
    expect(within(row("App")).getByText("v0.2.0")).toBeInTheDocument();
    expect(await within(row("API")).findByText("v0.2.0")).toBeInTheDocument();
  });

  it("still shows the app when the API cannot be reached", async () => {
    vi.mocked(api.getApiVersion).mockRejectedValue(new Error("down"));
    latest(NEW);
    render(<VersionInfo />);
    openIt();

    expect(await within(row("API")).findByText(/unavailable/i)).toBeInTheDocument();
    expect(within(row("App")).getByText("v0.2.0")).toBeInTheDocument();
    expect(screen.getByText(/couldn.t reach the api/i)).toBeInTheDocument();
    expect(screen.queryByText(/^you have the latest release/i)).not.toBeInTheDocument();
  });

  it("calls a build with no commit a development build and does not compare it", async () => {
    appBuild.commit = undefined;
    vi.mocked(api.getApiVersion).mockResolvedValue({ version: "dev", commit: "unknown" });
    latest(NEW);
    render(<VersionInfo />);
    openIt();

    expect(await within(row("API")).findByText(/dev build/i)).toBeInTheDocument();
    expect(within(row("App")).getByText(/dev build/i)).toBeInTheDocument();
    expect(screen.getByText(/development build/i)).toBeInTheDocument();
    expect(screen.queryByText(/newer release/i)).not.toBeInTheDocument();
  });

  it("checks again each time it is opened, so it never shows stale results", async () => {
    apiVersion("0.2.0", NEW);
    latest(NEW);
    render(<VersionInfo />);

    openIt();
    await screen.findByText(/you have the latest release/i);
    fireEvent.keyDown(document.activeElement ?? document.body, { key: "Escape" });
    await waitFor(() =>
      expect(screen.queryByText(/you have the latest release/i)).not.toBeInTheDocument()
    );

    latest(OLD);
    openIt();
    await waitFor(() => expect(release.getLatestCommit).toHaveBeenCalledTimes(2));
    expect(api.getApiVersion).toHaveBeenCalledTimes(2);
  });
});
