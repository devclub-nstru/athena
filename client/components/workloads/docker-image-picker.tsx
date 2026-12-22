"use client";

import { BadgeCheck, Download, Star } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import { Select } from "@/components/ui/select";
import { Skeleton } from "@/components/ui/skeleton";
import { formatBytes, formatCompactNumber } from "@/lib/format";
import {
  useDockerHubSearchQuery,
  useDockerHubTagsQuery,
} from "@/lib/queries";

interface DockerImagePickerProps {
  value: string;
  onChange: (value: string) => void;
  placeholder?: string;
}

export function DockerImagePicker({
  value,
  onChange,
  placeholder = "postgres:16-alpine",
}: DockerImagePickerProps) {
  const [open, setOpen] = useState(false);
  const [debounced, setDebounced] = useState("");
  const [selectedRepo, setSelectedRepo] = useState<string | null>(null);
  const rootRef = useRef<HTMLDivElement>(null);

  const [repoPart, tagPart = ""] = value.split(":", 2);
  const repoQuery = repoPart.trim();

  useEffect(() => {
    const timer = setTimeout(() => setDebounced(repoQuery), 300);
    return () => clearTimeout(timer);
  }, [repoQuery]);

  useEffect(() => {
    if (!open) return;
    function onClickOutside(e: MouseEvent) {
      if (rootRef.current && !rootRef.current.contains(e.target as Node)) {
        setOpen(false);
      }
    }
    function onKeyDown(e: KeyboardEvent) {
      if (e.key === "Escape") setOpen(false);
    }
    document.addEventListener("mousedown", onClickOutside);
    window.addEventListener("keydown", onKeyDown);
    return () => {
      document.removeEventListener("mousedown", onClickOutside);
      window.removeEventListener("keydown", onKeyDown);
    };
  }, [open]);

  const searchQuery = useDockerHubSearchQuery(
    debounced,
    open && debounced.length >= 2
  );
  const tagsQuery = useDockerHubTagsQuery(
    selectedRepo ?? "",
    Boolean(selectedRepo)
  );

  const results = searchQuery.data?.results ?? [];
  const tags = tagsQuery.data?.tags ?? [];
  const showDropdown = open && repoQuery.length >= 2;

  return (
    <div ref={rootRef} className="space-y-2">
      <div className="relative">
        <input
          id="wl-image"
          type="text"
          value={value}
          autoComplete="off"
          onFocus={() => setOpen(true)}
          onChange={(e) => {
            onChange(e.target.value);
            const nextRepo = e.target.value.split(":")[0].trim();
            if (selectedRepo && nextRepo !== selectedRepo) {
              setSelectedRepo(null);
            }
            setOpen(true);
          }}
          placeholder={placeholder}
          className="h-9 w-full rounded-md border border-border bg-background px-3 font-mono text-xs text-foreground placeholder:text-subtle focus:border-border-strong focus:outline-none"
        />

        {showDropdown && (
          <div className="absolute right-0 left-0 z-40 mt-1 max-h-64 overflow-y-auto rounded-md border border-border bg-surface-elevated p-1">
            {searchQuery.isLoading || searchQuery.isFetching ? (
              <div className="space-y-1.5 p-2">
                {Array.from({ length: 3 }).map((_, i) => (
                  <div key={i} className="space-y-1">
                    <Skeleton className="h-3.5 w-32 bg-zinc-800" />
                    <Skeleton className="h-3 w-full bg-zinc-800" />
                  </div>
                ))}
              </div>
            ) : searchQuery.isError ? (
              <p className="px-2.5 py-2 text-[11px] text-subtle">
                Could not reach Docker Hub search. You can still type an image directly.
              </p>
            ) : results.length === 0 ? (
              <p className="px-2.5 py-2 text-[11px] text-subtle">
                No matches on Docker Hub for &ldquo;{debounced}&rdquo;.
              </p>
            ) : (
              <ul className="space-y-0.5">
                {results.map((img) => (
                  <li key={img.name}>
                    <button
                      type="button"
                      onClick={() => {
                        setSelectedRepo(img.name);
                        onChange(img.name);
                        setOpen(false);
                      }}
                      className="w-full rounded px-2.5 py-2 text-left transition-colors hover:bg-zinc-800 cursor-pointer"
                    >
                      <div className="flex items-center justify-between gap-2">
                        <span className="inline-flex min-w-0 items-center gap-1.5">
                          <span className="truncate font-mono text-xs font-medium text-foreground">
                            {img.name}
                          </span>
                          {(img.is_official || img.is_verified) && (
                            <span
                              title={
                                img.is_official
                                  ? "Docker Official Image"
                                  : "Verified Publisher"
                              }
                              className="inline-flex shrink-0 items-center gap-0.5 rounded border border-emerald-900/60 bg-emerald-950/30 px-1.5 py-0.5 text-[10px] text-emerald-300"
                            >
                              <BadgeCheck className="h-2.5 w-2.5" aria-hidden="true" />
                              {img.is_official ? "official" : "verified"}
                            </span>
                          )}
                        </span>

                        <span className="inline-flex shrink-0 items-center gap-2.5 font-mono text-[10px] text-subtle">
                          <span className="inline-flex items-center gap-1">
                            <Download className="h-2.5 w-2.5" aria-hidden="true" />
                            {formatCompactNumber(img.pull_count)}
                          </span>
                          <span className="inline-flex items-center gap-1">
                            <Star className="h-2.5 w-2.5" aria-hidden="true" />
                            {formatCompactNumber(img.star_count)}
                          </span>
                        </span>
                      </div>
                      {img.description && (
                        <p className="mt-0.5 truncate text-[11px] text-subtle">
                          {img.description}
                        </p>
                      )}
                    </button>
                  </li>
                ))}
              </ul>
            )}
          </div>
        )}
      </div>

      {selectedRepo && (
        <div className="flex items-center gap-2">
          <span className="text-[11px] text-subtle">Tag</span>
          {tagsQuery.isLoading ? (
            <Skeleton className="h-8 flex-1" />
          ) : tagsQuery.isError || tags.length === 0 ? (
            <span className="text-[11px] text-subtle">
              Tags unavailable — type :<span className="font-mono">tag</span> manually
            </span>
          ) : (
            <Select
              value={tagPart}
              onChange={(tag) => onChange(`${selectedRepo}:${tag}`)}
              placeholder="Select tag (defaults to latest)"
              ariaLabel="Docker image tag"
              className="flex-1"
              options={tags.map((t) => ({
                value: t.name,
                label:
                  t.full_size > 0
                    ? `${t.name} (${formatBytes(t.full_size)})`
                    : t.name,
              }))}
            />
          )}
        </div>
      )}
    </div>
  );
}
