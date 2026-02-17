import { Fragment, type ReactNode } from "react";
import {
  Disclosure,
  DisclosureButton,
  DisclosurePanel,
  Transition,
} from "@headlessui/react";

interface CollapsibleProps {
  title: string;
  children: ReactNode;
  defaultOpen?: boolean;
  className?: string;
  buttonClassName?: string;
  panelClassName?: string;
}

export function Collapsible({
  title,
  children,
  defaultOpen = false,
  className = "",
  buttonClassName = "",
  panelClassName = "",
}: CollapsibleProps) {
  return (
    <Disclosure defaultOpen={defaultOpen}>
      <div className={className}>
        <DisclosureButton
          className={`w-full text-left px-3 py-2 rounded-md bg-surface-2/50 hover:bg-surface-2 transition-colors duration-150 flex items-center justify-between group cursor-pointer ${buttonClassName}`}
        >
          <span className="font-display text-[10px] font-semibold text-muted tracking-wider">
            {title}
          </span>
          <span className="text-subtle text-[10px] group-data-[open]:rotate-180 transition-transform duration-200">
            &#x25BC;
          </span>
        </DisclosureButton>
        <Transition
          as={Fragment}
          enter="ease-out duration-200"
          enterFrom="opacity-0 -translate-y-1"
          enterTo="opacity-100 translate-y-0"
          leave="ease-in duration-150"
          leaveFrom="opacity-100 translate-y-0"
          leaveTo="opacity-0 -translate-y-1"
        >
          <DisclosurePanel
            className={`px-3 py-2 text-[11px] text-muted font-mono leading-relaxed whitespace-pre-wrap ${panelClassName}`}
          >
            {children}
          </DisclosurePanel>
        </Transition>
      </div>
    </Disclosure>
  );
}
