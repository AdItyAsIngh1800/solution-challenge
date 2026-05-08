import { ClerkProvider } from "@clerk/nextjs";
import type { Metadata } from "next";
import { Inter, JetBrains_Mono } from "next/font/google";
import type { ReactNode } from "react";

import { ToastProvider } from "@/components/ui/toast";

import "./globals.css";
import { Providers } from "./providers";

const inter = Inter({ subsets: ["latin"], variable: "--bf-font-sans", display: "swap" });
const mono = JetBrains_Mono({ subsets: ["latin"], variable: "--bf-font-mono", display: "swap" });

export const metadata: Metadata = {
  title: "Bias Firewall",
  description: "Real-time fairness checks for ML decisions.",
};

export default function RootLayout({ children }: { children: ReactNode }) {
  return (
    <ClerkProvider>
      <html lang="en" className={`${inter.variable} ${mono.variable}`}>
        <body>
          <Providers>
            <ToastProvider>{children}</ToastProvider>
          </Providers>
        </body>
      </html>
    </ClerkProvider>
  );
}
