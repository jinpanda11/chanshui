"use client";

import { useEffect, useRef, useState } from "react";
import Icon from "@/components/Icon";
import { getSiteContact } from "@/lib/api";
import { useI18n } from "@/lib/i18n";

export default function ContactButton() {
  const { t } = useI18n();
  const [contact, setContact] = useState("");
  const [enabled, setEnabled] = useState(false);
  const [open, setOpen] = useState(false);
  const [copied, setCopied] = useState(false);
  const wrapRef = useRef<HTMLDivElement | null>(null);

  useEffect(() => {
    let alive = true;
    const ctrl = typeof AbortController === "function" ? new AbortController() : null;
    const load = (signal?: AbortSignal) => {
      getSiteContact(signal)
        .then((value) => {
          if (!alive) return;
          setContact(value.contact.trim());
          setEnabled(value.enabled);
        })
        .catch(() => {
          // 联系方式是可选展示，接口失败时直接隐藏入口。
        });
    };
    load(ctrl?.signal);
    const onUpdate = () => load();
    window.addEventListener("site-contact-updated", onUpdate);
    return () => {
      alive = false;
      ctrl?.abort();
      window.removeEventListener("site-contact-updated", onUpdate);
    };
  }, []);

  useEffect(() => {
    if (!open) return;
    const onDown = (event: MouseEvent) => {
      if (wrapRef.current && !wrapRef.current.contains(event.target as Node)) {
        setOpen(false);
      }
    };
    document.addEventListener("mousedown", onDown);
    return () => document.removeEventListener("mousedown", onDown);
  }, [open]);

  if (!contact || !enabled) return null;

  const href = /^https?:\/\//i.test(contact)
    ? contact
    : /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(contact)
      ? `mailto:${contact}`
      : "";

  if (href) {
    return (
      <a
        className="theme-trigger contact-entry"
        href={href}
        target="_blank"
        rel="noopener noreferrer"
        title={contact}
      >
        <Icon name="feedback" width="15" height="15" />
        <span className="tool-label">{t("联系站长")}</span>
      </a>
    );
  }

  const copy = async () => {
    try {
      await navigator.clipboard.writeText(contact);
      setCopied(true);
      window.setTimeout(() => setCopied(false), 1600);
    } catch {
      setCopied(false);
    }
  };

  return (
    <div className="contact-entry-wrap" ref={wrapRef}>
      <button
        type="button"
        className="theme-trigger contact-entry"
        onClick={() => setOpen((value) => !value)}
        aria-expanded={open}
        aria-haspopup="dialog"
        title={contact}
      >
        <Icon name="feedback" width="15" height="15" />
        <span className="tool-label">{t("联系站长")}</span>
      </button>
      {open && (
        <div
          className="contact-popover"
          role="dialog"
          aria-label={t("联系方式")}
        >
          <p className="contact-text">{contact}</p>
          <button type="button" className="contact-copy" onClick={() => void copy()}>
            <Icon name="copy" width="14" height="14" />
            {copied ? t("已复制") : t("复制")}
          </button>
        </div>
      )}
    </div>
  );
}
