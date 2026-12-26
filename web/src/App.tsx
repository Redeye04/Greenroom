import { PublicEventPage } from "./public/PublicEventPage";
import { ClaimStatusView, CrewCueView, ReceiptDropView } from "./mobile/MobileViews";
import { WorkspaceApp } from "./workspace/WorkspaceApp";

export default function App() {
  const path = window.location.pathname;

  // Public Event Page & Live Kiosk ("Now & Next")
  const kioskMatch = path.match(/^\/p\/([^/]+)\/kiosk\/?$/);
  if (kioskMatch) {
    return <PublicEventPage slug={decodeURIComponent(kioskMatch[1])} kiosk />;
  }
  const pubMatch = path.match(/^\/p\/([^/]+)\/?$/);
  if (pubMatch) {
    return <PublicEventPage slug={decodeURIComponent(pubMatch[1])} />;
  }

  // Zero-Login Mobile Capability Links
  const dropMatch = path.match(/^\/drop\/([^/]+)\/?$/);
  if (dropMatch) {
    return <ReceiptDropView token={decodeURIComponent(dropMatch[1])} />;
  }
  const claimMatch = path.match(/^\/claim\/([^/]+)\/?$/);
  if (claimMatch) {
    return <ClaimStatusView token={decodeURIComponent(claimMatch[1])} />;
  }
  const crewMatch = path.match(/^\/crew\/([^/]+)\/?$/);
  if (crewMatch) {
    return <CrewCueView token={decodeURIComponent(crewMatch[1])} />;
  }

  return <WorkspaceApp />;
}
