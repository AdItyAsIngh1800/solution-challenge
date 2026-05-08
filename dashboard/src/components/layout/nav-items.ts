import { ClipboardCheck, FileSearch, LayoutDashboard, Settings, Sliders } from "lucide-react";
import type { ComponentType, SVGProps } from "react";

export type NavItem = {
  href: string;
  label: string;
  icon: ComponentType<SVGProps<SVGSVGElement>>;
};

export const NAV_ITEMS: NavItem[] = [
  { href: "/", label: "Dashboard", icon: LayoutDashboard },
  { href: "/queue", label: "Review Queue", icon: ClipboardCheck },
  { href: "/rules", label: "Rules", icon: Sliders },
  { href: "/audit", label: "Audit Log", icon: FileSearch },
  { href: "/settings", label: "Settings", icon: Settings },
];
