import { Person } from "@/types";
import AddPerson from "./AddPerson";
import Avatar from "./Avatar";

interface PersonPickerProps {
  people: Person[];
  value: string | null;
  onChange: (id: string | null) => void;
  onAdded: (person: Person) => void;
}

/** Name labels to put on a task. Choosing the selected one again takes it off. */
export default function PersonPicker({ people, value, onChange, onAdded }: PersonPickerProps) {
  return (
    <div role="group" aria-labelledby="assigned">
      <p id="assigned" className="mb-1.5 text-sm font-medium text-soft">
        Assigned to
      </p>
      <div className="-ml-1 flex max-h-40 flex-wrap items-start gap-1.5 overflow-y-auto p-1">
        {people.map((person) => {
          const selected = person.id === value;
          return (
            <button
              key={person.id}
              type="button"
              aria-pressed={selected}
              onClick={() => onChange(selected ? null : person.id)}
              className={`flex h-9 max-w-full items-center gap-2 rounded-full pr-3.5 pl-1.5 text-sm font-medium transition-colors duration-200 ${selected ? "bg-ink text-white" : "bg-mist hover:bg-lane"}`}
            >
              <Avatar person={person} size={24} />
              <span className="truncate">{person.name}</span>
            </button>
          );
        })}
        <AddPerson
          onAdded={(person) => {
            onAdded(person);
            onChange(person.id);
          }}
        />
      </div>
    </div>
  );
}
