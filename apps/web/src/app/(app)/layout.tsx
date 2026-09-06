import { Masthead } from "@/components/masthead";
import { requireAccount } from "@/lib/client";

/**
 * Shell for every signed-in page. Middleware has already guaranteed a session,
 * so this only has to load the account for the masthead.
 */
export default async function AppLayout({ children }: { children: React.ReactNode }) {
  const { account } = await requireAccount();

  return (
    <>
      <Masthead account={account} />
      <main className="shell">{children}</main>
    </>
  );
}
