"use client";

import { CheckCircle, XCircle, ArrowRight } from "lucide-react";
import type { MerkleProofResponse } from "@/lib/api";

interface MerkleTreeViewerProps {
  proof: MerkleProofResponse;
}

/**
 * MerkleTreeViewer renders a visual Merkle inclusion proof.
 * Shows the path from the ballot's leaf hash up to the root,
 * with sibling hashes and direction indicators at each level.
 */
export default function MerkleTreeViewer({ proof }: MerkleTreeViewerProps) {
  return (
    <div className="rounded-xl border border-zinc-800 bg-zinc-900/50 p-6 space-y-6">
      {/* Verification Status Header */}
      <div className="flex items-center justify-between">
        <h2 className="text-lg font-semibold text-zinc-100">
          Merkle Inclusion Proof
        </h2>
        {proof.verified ? (
          <div className="flex items-center gap-2 rounded-full bg-emerald-500/10 border border-emerald-500/20 px-3 py-1.5">
            <CheckCircle className="h-4 w-4 text-emerald-400" />
            <span className="text-sm font-bold text-emerald-400">VERIFIED</span>
          </div>
        ) : (
          <div className="flex items-center gap-2 rounded-full bg-red-500/10 border border-red-500/20 px-3 py-1.5">
            <XCircle className="h-4 w-4 text-red-400" />
            <span className="text-sm font-bold text-red-400">INVALID</span>
          </div>
        )}
      </div>

      {/* Proof Metadata */}
      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
        <InfoField label="Receipt ID" value={proof.receipt_id} mono />
        <InfoField label="Leaf Index" value={`#${proof.leaf_index}`} />
      </div>

      {/* Ballot Hash (Leaf) */}
      <div className="space-y-2">
        <label className="text-xs font-semibold uppercase tracking-wider text-zinc-500">
          Ballot Hash (Leaf)
        </label>
        <div className="rounded-lg bg-zinc-950 border border-zinc-800 p-3">
          <code className="break-all font-mono text-xs text-emerald-400">
            {proof.ballot_hash}
          </code>
        </div>
      </div>

      {/* Proof Path Visualization */}
      <div className="space-y-2">
        <label className="text-xs font-semibold uppercase tracking-wider text-zinc-500">
          Proof Path (Leaf → Root)
        </label>
        <div className="space-y-2">
          {proof.siblings.map((sibling, i) => (
            <div key={i} className="flex items-center gap-2">
              {/* Level indicator */}
              <div className="flex h-6 w-6 items-center justify-center rounded bg-zinc-800 text-xs font-bold text-zinc-500">
                {i}
              </div>

              {/* Direction arrow */}
              <div
                className={`flex h-6 items-center justify-center rounded px-2 text-[10px] font-bold uppercase tracking-wider ${
                  proof.directions[i] === 0
                    ? "bg-blue-500/10 border border-blue-500/20 text-blue-400"
                    : "bg-amber-500/10 border border-amber-500/20 text-amber-400"
                }`}
              >
                {proof.directions[i] === 0 ? "L" : "R"}
              </div>

              {/* Sibling hash */}
              <div className="flex-1 rounded-lg bg-zinc-950 border border-zinc-800 px-3 py-1.5">
                <code className="break-all font-mono text-[11px] text-zinc-400">
                  {sibling}
                </code>
              </div>

              <ArrowRight className="h-3 w-3 text-zinc-700 flex-shrink-0" />
            </div>
          ))}
        </div>
      </div>

      {/* Merkle Root */}
      <div className="space-y-2">
        <label className="text-xs font-semibold uppercase tracking-wider text-zinc-500">
          Merkle Root
        </label>
        <div
          className={`rounded-lg border p-3 ${
            proof.verified
              ? "bg-emerald-500/5 border-emerald-500/20"
              : "bg-red-500/5 border-red-500/20"
          }`}
        >
          <code
            className={`break-all font-mono text-xs ${
              proof.verified ? "text-emerald-400" : "text-red-400"
            }`}
          >
            {proof.merkle_root}
          </code>
        </div>
      </div>

      {/* Raw Proof Data (collapsible) */}
      <details className="group">
        <summary className="cursor-pointer text-xs font-semibold uppercase tracking-wider text-zinc-600 hover:text-zinc-400 transition-colors">
          Raw Proof Data ▸
        </summary>
        <div className="mt-3 rounded-lg bg-zinc-950 border border-zinc-800 p-4">
          <pre className="overflow-x-auto font-mono text-[11px] text-zinc-500 whitespace-pre-wrap">
            {JSON.stringify(
              {
                receipt_id: proof.receipt_id,
                ballot_hash: proof.ballot_hash,
                leaf_index: proof.leaf_index,
                merkle_root: proof.merkle_root,
                siblings: proof.siblings,
                directions: proof.directions,
                verified: proof.verified,
              },
              null,
              2
            )}
          </pre>
        </div>
      </details>
    </div>
  );
}

/** Helper component for labeled metadata fields. */
function InfoField({
  label,
  value,
  mono = false,
}: {
  label: string;
  value: string;
  mono?: boolean;
}) {
  return (
    <div className="rounded-lg bg-zinc-950 border border-zinc-800 p-3">
      <div className="text-[10px] font-semibold uppercase tracking-wider text-zinc-600 mb-1">
        {label}
      </div>
      <div
        className={`text-sm text-zinc-200 ${
          mono ? "font-mono text-xs break-all" : ""
        }`}
      >
        {value}
      </div>
    </div>
  );
}
