import { Button, ListRow, Screen, TextField } from '@simplegoapp/kit';
import { useState, type JSX } from 'react';
import { FlatList } from 'react-native';

const page = 51;

/** The long list the UI standard's B1 and D1 visit: a field, then rows that scroll inside the screen down to "Load more". */
export default function LongList(): JSX.Element {
  const [filter, setFilter] = useState('');
  const [count, setCount] = useState(page);
  const rows = Array.from({ length: count }, (_, index) => `Row ${index + 1}`).filter((row) => row.includes(filter));

  return (
    <Screen title="Long list" scroll={false}>
      <TextField label="Filter" value={filter} onChange={setFilter} />
      <FlatList
        data={rows}
        keyExtractor={(row) => row}
        keyboardShouldPersistTaps="handled"
        renderItem={({ item }) => <ListRow title={item} onPress={() => {}} />}
        ListFooterComponent={<Button label="Load more" onPress={() => setCount(count + page)} />}
      />
    </Screen>
  );
}
