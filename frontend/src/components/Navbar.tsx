"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { Shield, Vote, BarChart3, Search } from "lucide-react";

/**
 * Navbar component with VoteNet 2026 branding and route navigation.
 * Active route is highlighted with a green accent.
 */
export default function Navbar() {
  const pathname = usePathname();

  const links = [
    { href: "/", label: "Vote", icon: Vote },
    { href: "/admin", label: "Live Tally", icon: BarChart3 },
    { href: "/verify", label: "Verify", icon: Search },
  ];

  return (
    <nav className="sticky top-0 z-50 border-b border-zinc-800 bg-zinc-950/80 backdrop-blur-xl">
      <div className="mx-auto flex max-w-7xl items-center justify-between px-6 py-3">
        {/* Logo */}
        <Link href="/" className="flex items-center gap-2 group">
          <div className="flex h-8 w-8 items-center justify-center rounded-lg bg-emerald-500/10 border border-emerald-500/20 group-hover:bg-emerald-500/20 transition-colors">
            <Shield className="h-4 w-4 text-emerald-400" />
          </div>
          <div>
            <span className="text-sm font-bold tracking-widest text-zinc-100">
              VOTENET
            </span>
            <span className="ml-1.5 text-xs font-medium text-emerald-400">
              2026
            </span>
          </div>
        </Link>

        {/* Navigation Links */}
        <div className="flex items-center gap-1">
          {links.map(({ href, label, icon: Icon }) => {
            const isActive = pathname === href;
            return (
              <Link
                key={href}
                href={href}
                className={`flex items-center gap-2 rounded-lg px-3 py-2 text-sm font-medium transition-all duration-200 ${
                  isActive
                    ? "bg-emerald-500/10 text-emerald-400 border border-emerald-500/20"
                    : "text-zinc-400 hover:text-zinc-200 hover:bg-zinc-800/50"
                }`}
              >
                <Icon className="h-4 w-4" />
                {label}
              </Link>
            );
          })}
        </div>

        {/* Status Badge */}
        <div className="flex items-center gap-2">
          <div className="flex items-center gap-1.5 rounded-full bg-zinc-900 border border-zinc-800 px-3 py-1.5">
            <span className="relative flex h-2 w-2">
              <span className="absolute inline-flex h-full w-full animate-ping rounded-full bg-emerald-400 opacity-75" />
              <span className="relative inline-flex h-2 w-2 rounded-full bg-emerald-500" />
            </span>
            <span className="text-xs font-medium text-zinc-400">
              Polls Open
            </span>
          </div>
        </div>
      </div>
    </nav>
  );
}
