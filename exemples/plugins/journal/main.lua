-- Ouvre la note du jour dans le carnet « Journal », et la crée au besoin.

local notebook_name = "Journal"

local function find_notebook()
  for _, notebook in ipairs(notes.notebooks()) do
    if notebook.name == notebook_name then
      return notebook
    end
  end
end

local function find_note(notebook, title)
  for _, note in ipairs(notes.list(notebook.id)) do
    if note.title == title then
      return note.id
    end
  end
end

local function open_today()
  local notebook = find_notebook()
  if not notebook then
    notes.message("Créez d'abord un carnet nommé « " .. notebook_name .. " »")
    return
  end
  local title = notes.today()
  notes.open(find_note(notebook, title) or notes.create(notebook.id, title))
end

notes.register_command {
  name = "Note du jour",
  description = "Ouvre la note du jour dans le carnet « Journal ». Elle est créée si elle n'existe pas.",
  run = open_today,
}
