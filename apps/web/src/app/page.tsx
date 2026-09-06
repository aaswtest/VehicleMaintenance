import { redirect } from "next/navigation";

// Middleware has already decided whether there is a session, so the root only
// has to pick a destination.
export default function Home() {
  redirect("/garage");
}
