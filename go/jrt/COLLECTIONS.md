# jrt collections, streams, functional (for the translator and the other jrt files)

- Types: `*List[T]`, `*Map[K,V]`, `*Set[T]`, `*Deque[T]`, `*Entry[K,V]` (Map.Entry), `*Properties`, `Iterator[T]` (interface), `*Optional[T]`, `*Stream[T]`, `*DoubleStream`,
  `*IntStream`, `*LongStream`, `*Collector[T,R]`. Aliases with the Java names exist: ArrayList, LinkedHashMap, HashMap, TreeMap, EnumMap, HashSet, LinkedHashSet, TreeSet, ArrayDeque, Collection.
- **Functions, not methods**: `l.sort(c)` is `jrt.List_sort(l, c)`, `s.filter(p).map(f)` is `jrt.Stream_map(jrt.Stream_filter(s, p), f)`. Go compiles every method of a generic type again for each
  element type in each package that mentions it, used or not; that was 7 of 10 symbols and three quarters of the compile time. Methods are only what is everywhere: List `Size IsEmpty Get Set Add All`,
  Map `Size IsEmpty Get Put ContainsKey`, Set `Size IsEmpty Contains Add All`, Deque `Size IsEmpty Add All`, Entry `GetKey GetValue`, Optional `Get IsPresent`, Box `Unbox Raw IsNull`, Stream none
  (the same list is in `go/translate/Model.java`). For the rest one method, `dyn()`, gives toString, equals, hashCode and the `<?>` views (dynamic.go).
- New code in jrt: keep what needs no T out of generic functions (map_node.go: tables link plain nodes; arrays_timsort.go sorts places), and no closure more than needed in the ones that stay.
- Constructors and factories with no argument to infer from need explicit type arguments, in Java's order: `jrt.NewArrayList[T]()`, `jrt.NewHashMap[K,V]()`, `jrt.NewEnumMap[K,V](class)`,
  `jrt.Collections_emptyList[T]()`, `jrt.Collectors_toList[T]()`, `jrt.Comparator_reverseOrder[T]()`. The rest infer; giving them anyway is always fine.
- Own-type-parameter functions: `jrt.Stream_map[T,R](s, f)`, `jrt.Stream_collect[T,R](s, c)` (no A), `jrt.IntStream_mapToObj[U](s, f)`, `jrt.List_toArray[U,T](l, arr)`.
- for-each: `for x := range c.All()` on List, Set, Deque, Stream-free; `for e := range jrt.Map_entrySet(m).All()` then `e.GetKey()`, `e.GetValue()`. break/return/continue inside are fine. Fail-fast like Java.
  For a List in hot code `for i := int32(0); i < l.Size(); i++ { x := l.Get(i) }` is the fastest.
- Parameters that take any Collection (`NewArrayList_Collection`, `AddAll`, `NewHashSet_Collection`, `Collections_max`, ...) take `Coll[T]` (Size + All), so a List, Set or Map view all fit. `Iterable[T]` = All only.
  A Set where the Java type is `Collection<T>` (a variable, field or parameter of ours): `jrt.Set_asCollection(s)` is a live `*List[T]` view.
- `List<Sub>` where `List<? extends Super>` is wanted: `jrt.List_view[Super](l, func(x Sub) Super { return x })`, live read-only view.
- Wildcards: `v instanceof List<?>` = `jrt.List_is(v)`, `(List<?>) v` = `jrt.List_wild(v)` → `*List[any]` live view (elements as they'd sit in an Object). Same `Map_is`, `Map_wild` → `*Map[any,any]`, `Set_is`,
  `Set_wild`, `Collection_is`. Unchecked casts `(Map<String,Object>) v` = `jrt.Map_cast[K,V](v)`, `jrt.List_cast[T](v)`: the same object when the types fit, else a view; ClassCastException if it isn't one.
- A missing `Map[K,string]` key gives `NullString`, a missing boxed value gives the null `Box`, `any` nil.
- Functional interfaces are named Go func types, so a func literal passes straight in and a class's method value too (`obj.ApplyAsDouble`). Just call them: `f(x)`. The ones without a type parameter also
  have Java's method (`DoubleSupplier.GetAsDouble()`). `jrt.Comparator_reversed(c)`, `jrt.Predicate_negate(p)`. `Runnable` and `Callable[T]` are here too.
- Type parameters Java has and Go doesn't: the collector's accumulation type (`?`/`A`) and the map type `M` are left out: `Collectors_groupingBy_Function_Supplier_Collector[T,K,D](f, mk, down)`.
- Overloads that aren't in jdk-go.tsv have the suffixed names (`Arrays_toString_doubleArray`, `List_remove_Object`, `Stream_reduce_BinaryOperator`, collections_names.go). `Collection.remove(Object)` on a variable of type
  Collection is `List_remove_Object`, as `List_remove` takes an index.
- Not there on purpose (a compile error): synchronized/concurrent collections, PriorityQueue, access-ordered LinkedHashMap, live subMap/headMap/descendingMap views, listIterator, EnumSet.allOf, parallelSort.
- `parallel()`: forEach, reduce, collect, sum and toArray run on goroutines. Results don't depend on the threads: reduce and collect join in the tree Java makes on the 24-thread PC the reference is from
  (`leafTarget`). forEach's order is open, as in Java. anyMatch, limit, distinct and findFirst go in order. An exception inside comes out once, after all workers stopped (the lowest index that failed).
- Reading one collection from several goroutines is fine, writing isn't.
- HashMap order of a class without hashCode, and of enum keys, is random in Java. Here an enum hashes by its name, other objects by address.
- `Properties` has ConcurrentHashMap's own bin order. `store` isn't there.
- Checked against the JVM: `testdata/CollsProbe.java` (4875 cases, `testdata/colls.java.txt`), `colls_java_test.go`.
