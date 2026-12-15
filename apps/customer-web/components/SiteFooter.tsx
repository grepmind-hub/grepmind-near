export function SiteFooter() {
  return (
    <footer className="mt-16 border-t border-teal-100/80 bg-white pb-20 sm:pb-0 dark:border-slate-800 dark:bg-[#0B1320]">
      <div className="mx-auto grid max-w-6xl gap-8 px-4 py-10 sm:grid-cols-4">
        <div className="sm:col-span-2">
          <p className="text-base font-extrabold text-teal-deep dark:text-teal-200">
            Abashyaka <span className="font-bold opacity-80">| ଆବଶ୍ୟକ</span>
          </p>
          <p className="mt-2 max-w-md text-sm text-slate-500 dark:text-slate-400">
            Everything nearby. One tap away. Local shops, food, doctors, transport vehicles, services and verified offers across Odisha.
          </p>
        </div>
        <div className="text-sm text-slate-600 dark:text-slate-300">
          <p className="mb-2 font-bold text-slate-800 dark:text-slate-100">Discover</p>
          <ul className="space-y-1.5">
            <li><a className="transition hover:text-teal" href="/customer/search">Search everything</a></li>
            <li><a className="transition hover:text-teal" href="/customer/transport">Passenger &amp; Goods Transport</a></li>
            <li><a className="transition hover:text-teal" href="/customer/#offers">Live offers</a></li>
            <li><a className="transition hover:text-teal" href="/customer/#popular">Popular near you</a></li>
          </ul>
        </div>
        <div className="text-sm text-slate-600 dark:text-slate-300">
          <p className="mb-2 font-bold text-slate-800 dark:text-slate-100">Your account</p>
          <ul className="space-y-1.5">
            <li><a className="transition hover:text-teal" href="/customer/cart">Cart &amp; Checkout</a></li>
            <li><a className="transition hover:text-teal" href="/customer/activity">My Activity &amp; Invoices</a></li>
            <li><a className="transition hover:text-teal" href="/customer/saved">Saved places</a></li>
            <li><a className="transition hover:text-teal" href="/customer/profile">Profile &amp; Addresses</a></li>
          </ul>
        </div>
      </div>
      <div className="border-t border-slate-100 py-4 text-center text-xs text-slate-400 dark:border-slate-800">
        © {new Date().getFullYear()} Abashyaka. Built for neighbourhoods in Odisha.
      </div>
    </footer>
  );
}
