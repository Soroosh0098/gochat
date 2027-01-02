# GoChat v1.11.0 — account workspace and private contacts

- Replaced the long settings dialog with five clear sections: Profile,
  Preferences, Privacy & security, App & updates, and owner-only Server & invites.
  On mobile it uses a focused responsive layout with accessible keyboard
  navigation, visible focus, RTL and dark/light themes.
- Profiles keep the unique contact ID easy to copy, share or display as a local
  QR code. New chat can read it from a photo (decoded on the device) and
  prefill the existing exact-ID search. A mismatched server is rejected;
  the user still selects the result and explicitly creates the conversation.
  This is a contact QR, not the device fingerprint verification QR.
- Existing device verification, session revocation, invitations, notification
  controls, appearance/language and application updates remain available in
  their appropriate sections. Security session data loads on demand.
- No change to encryption, database format, or authorization. Existing
  conversation history and all keys are preserved.

Browser tests exercise real local QR decoding, other-server rejection, keyboard
and focus restoration, profile draft persistence, owner-only controls, and
portrait, landscape, Persian RTL and dark theme. The screenshots are from
disposable authenticated test users.
