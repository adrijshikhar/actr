import { Note } from '@/components/ui/note';

export function UnencryptedNote() {
  return (
    <Note tone="amber" title="This connection is not encrypted">
      Others in this network can read your access key. Use an HTTPS address, or set allow_http in web.yaml if you trust the network.
    </Note>
  );
}
