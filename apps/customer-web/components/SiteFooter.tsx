export function SiteFooter() {
  return (
    <footer className="mt-16 border-t border-teal-100 bg-white dark:border-slate-800 dark:bg-[#0B1320]">
      <div className="mx-auto grid max-w-6xl gap-8 px-4 py-10 sm:grid-cols-3">
        <div>
          <p className="text-base font-extrabold text-teal-deep dark:text-teal-200">Abashyaka</p>
          <p className="mt-2 text-sm text-slate-500 dark:text-slate-400">
            Everything nearby. One tap away. Local shops, services, healthcare and offers across Jajpur &amp; Cuttack.
          </p>
        </div>
        <div className="text-sm text-slate-600 dark:text-slate-300">
          <p className="mb-2 font-bold text-slate-800 dark:text-slate-100">Discover</p>
          <ul className="space-y-1.5">
            <li><a className="hover:text-teal" href="/customer/search">Search everything</a></li>
            <li><a className="hover:text-teal" href="/customer/#offers">Live offers</a></li>
            <li><a className="hover:text-teal" href="/customer/#popular">Popular near you</a></li>
          </ul>
        </div>
        <div className="text-sm text-slate-600 dark:text-slate-300">
          <p className="mb-2 font-bold text-slate-800 dark:text-slate-100">Your account</p>
          <ul className="space-y-1.5">
            <li><a className="hover:text-teal" href="/customer/cart">Cart</a></li>
            <li><a className="hover:text-teal" href="/customer/activity">My Activity</a></li>
            <li><a className="hover:text-teal" href="/customer/saved">Saved places</a></li>
          </ul>
        </div>
      </div>
      <div className="border-t border-slate-100 py-4 text-center text-xs text-slate-400 dark:border-slate-800">
        © {new Date().getFullYear()} Abashyaka · Grepmind. Made for neighbourhoods in Odisha.
      </div>
    </footer>
  );
}
