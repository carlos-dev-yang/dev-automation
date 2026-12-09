CREATE TABLE publication_applications (
 publication_id TEXT NOT NULL REFERENCES publications(id),
 kind TEXT NOT NULL,
 command_id TEXT NOT NULL,
 record_json TEXT NOT NULL,
 PRIMARY KEY(publication_id,kind,command_id)
);
