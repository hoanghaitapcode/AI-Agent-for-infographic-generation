import {it,expect} from "vitest";
import {coverageHint, editorialWarnings} from "./editorialWarnings";
import type {Group} from "./useContentReview";

it("flags repeated wording and missing units without changing the draft",()=>{
 const item={label:"Tỷ lệ 15",description:"",origin:"source" as const,quote:"Tỷ lệ 15%"};
 const group:Group={heading:"Tỷ lệ",visual:"",kind:"list",items:[item,{...item,quote:"",description:item.label},{...item,excluded:true}]};
 expect(editorialWarnings(group,true)).toHaveLength(2);
 expect(item.label).toBe("Tỷ lệ 15");
 expect(editorialWarnings({...group,excluded:true},true)).toEqual([]);
 expect(editorialWarnings({...group,items:[{...item,label:"Tỷ lệ 15%"}]},true)).toEqual([]);
 expect(editorialWarnings({...group,items:[{...item,label:"Kiểm thử",description:"Kiểm thử."}]},false)).toHaveLength(1);
});

it("checks visible rows and does not change a draft", () => {
 const row:Group={heading:"Foods",kind:"comparison",relationship:"paired",visual:"",items:
   ["A","B"].map(label=>({label,origin:"ai",quote:"",description:""}))};
 const draft = {title:"",subtitle:"",hero:"",audience:"",goal:"",missing:[],
    designIntent:{structure:"comparison"},sections:[row,{...row,items:[...row.items].reverse()}]};
 expect(coverageHint(draft,false)).toContain("column order");
 expect(coverageHint({...draft,sections:[row,row]},true)).toBe("");
 expect(coverageHint({...draft,sections:[row,{...row,excluded:true}]},true)).toBe("");
 expect(coverageHint({...draft,designIntent:{structure:"cycle"}},true)).toContain("chu trình");
 expect(coverageHint({...draft,designIntent:{structure:"timeline"}},false)).toContain("milestone");
 expect(row.items[0].label).toBe("A");
});
