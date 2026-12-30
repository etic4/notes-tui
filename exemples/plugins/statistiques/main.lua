-- Compte les notes et les mots du carnet où l'on se trouve.

local function find_notebook(id)
  for _, notebook in ipairs(notes.notebooks()) do
    if notebook.id == id then
      return notebook
    end
  end
end

local function count_words(text)
  local count = 0
  for _ in text:gmatch("%S+") do
    count = count + 1
  end
  return count
end

local function with_unit(count, singular, plural)
  if count > 1 then
    return count .. " " .. plural
  end
  return count .. " " .. singular
end

local function show_statistics()
  local notebook = find_notebook(notes.current().notebook_id)
  if not notebook then
    notes.message("Créez d'abord un carnet")
    return
  end
  local word_count = 0
  for _, summary in ipairs(notes.list(notebook.id)) do
    word_count = word_count + count_words(notes.read(summary.id).body)
  end
  notes.message(notebook.name .. " : "
    .. with_unit(notebook.note_count, "note", "notes") .. ", "
    .. with_unit(word_count, "mot", "mots"))
end

notes.register_command {
  name = "Statistiques du carnet",
  description = "Compte les notes et les mots du carnet courant.",
  run = show_statistics,
}
