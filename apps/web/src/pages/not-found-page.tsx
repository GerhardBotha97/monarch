import { Link } from "react-router-dom";
import { ArrowLeft, Compass } from "lucide-react";
import { Brand } from "../components/layout/brand";

export function NotFoundPage() {
  return (
    <div className="flex min-h-screen flex-col items-center justify-center px-6">
      <div className="w-full max-w-md space-y-8 text-center">
        <div className="flex justify-center">
          <Brand />
        </div>
        <div className="space-y-3">
          <div className="mx-auto flex size-12 items-center justify-center rounded-xl border border-zinc-800 bg-zinc-900/70">
            <Compass className="size-5 text-zinc-500" />
          </div>
          <h1 className="text-2xl font-semibold tracking-tight text-zinc-50">Page not found</h1>
          <p className="text-sm leading-relaxed text-zinc-500">
            The requested route does not exist. Use the sidebar to return to an implemented control-plane page.
          </p>
        </div>
        <Link
          to="/"
          className="focus-ring inline-flex items-center gap-2 rounded-lg text-sm text-amber-300 hover:text-amber-200"
        >
          <ArrowLeft className="size-4" /> Return to overview
        </Link>
      </div>
    </div>
  );
}
