import { User } from "@/types";
import Avatar from "./Avatar";

interface AccountMenuProps {
  user: User;
  onMembers: () => void;
  onPassword: () => void;
  onLogOut: () => void;
}

export default function AccountMenu({ user, onMembers, onPassword, onLogOut }: AccountMenuProps) {
  const items = [
    ...(user.role === "EXEC" ? [{ label: "Members", action: onMembers }] : []),
    { label: "Change password", action: onPassword },
    { label: "Log out", action: onLogOut },
  ];

  return (
    <>
      <button popoverTarget="account" aria-label="Account" className="rounded-full transition-transform duration-200 hover:scale-105">
        <Avatar user={user} size={40} />
      </button>
      <div
        id="account"
        popover="auto"
        className="absolute inset-auto top-20 right-4 w-56 rounded-2xl bg-white p-2 text-ink shadow-lift md:top-24 md:right-[max(2rem,calc(50vw-53rem))]"
      >
        <p className="truncate px-3 pt-2 text-sm font-semibold">{user.full_name}</p>
        <p className="mb-2 truncate px-3 text-xs text-soft">{user.email}</p>
        {items.map((item) => (
          <button key={item.label} popoverTarget="account" popoverTargetAction="hide" onClick={item.action} className="menu-item">
            {item.label}
          </button>
        ))}
      </div>
    </>
  );
}
